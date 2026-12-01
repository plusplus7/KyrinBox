//go:build cgo && !js

// Native SSH primitives. libssh handles private-key formats including OpenSSH
// bcrypt. age SSH stanza construction follows filippo.io/age/agessh v1.3.2.
#include "kernel.h"
#include <algorithm>
#include <cstring>
#include <libssh/libssh.h>
#include <memory>
#include <openssl/core_names.h>
#include <openssl/evp.h>
#include <openssl/kdf.h>
#include <openssl/param_build.h>
#include <openssl/pem.h>
#include <openssl/rsa.h>
#include <sodium.h>
#include <stdexcept>
#include <string>
#include <vector>

namespace {
using Bytes = std::vector<unsigned char>;
struct Secret : Bytes {
  using Bytes::Bytes;
  ~Secret() {
    if (!empty())
      sodium_memzero(data(), size());
  }
};
struct SecretString : std::string {
  using std::string::string;
  ~SecretString() {
    if (!empty())
      sodium_memzero(data(), size());
  }
};
struct Key {
  EVP_PKEY *p = nullptr;
  Bytes wire;
  Secret ed;
  bool rsa = false;
  ~Key() { EVP_PKEY_free(p); }
};
struct Reader {
  const unsigned char *p;
  size_t n;
  Bytes str() {
    if (n < 4)
      throw std::runtime_error("short SSH string");
    size_t l = (size_t(p[0]) << 24) | (size_t(p[1]) << 16) |
               (size_t(p[2]) << 8) | p[3];
    p += 4;
    n -= 4;
    if (l > n)
      throw std::runtime_error("short SSH value");
    Bytes b(p, p + l);
    p += l;
    n -= l;
    return b;
  }
};
std::string text(const Bytes &b) { return std::string(b.begin(), b.end()); }
Bytes decode(const std::string &input) {
  SecretString s;
  if (input.size() > 1 << 20)
    throw std::runtime_error("large base64");
  s.reserve(input.size() + 4);
  s.assign(input.data(), input.size());
  while (s.size() % 4)
    s += '=';
  Bytes b(s.size());
  int n = EVP_DecodeBlock(b.data(),
                          reinterpret_cast<const unsigned char *>(s.data()),
                          int(s.size()));
  if (n < 0)
    throw std::runtime_error("base64");
  if (!s.empty() && s.back() == '=')
    n--;
  if (s.size() > 1 && s[s.size() - 2] == '=')
    n--;
  b.resize(n);
  return b;
}
EVP_PKEY *rsaKey(const Bytes &n, const Bytes &e) {
  BIGNUM *bn = BN_bin2bn(n.data(), int(n.size()), nullptr),
         *be = BN_bin2bn(e.data(), int(e.size()), nullptr);
  if (!bn || !be || BN_num_bits(bn) < 2048) {
    BN_free(bn);
    BN_free(be);
    throw std::runtime_error("weak RSA");
  }
  OSSL_PARAM_BLD *b = OSSL_PARAM_BLD_new();
  OSSL_PARAM_BLD_push_BN(b, OSSL_PKEY_PARAM_RSA_N, bn);
  OSSL_PARAM_BLD_push_BN(b, OSSL_PKEY_PARAM_RSA_E, be);
  OSSL_PARAM *params = OSSL_PARAM_BLD_to_param(b);
  EVP_PKEY_CTX *c = EVP_PKEY_CTX_new_from_name(nullptr, "RSA", nullptr);
  EVP_PKEY *p = nullptr;
  int ok = c && params && EVP_PKEY_fromdata_init(c) > 0 &&
           EVP_PKEY_fromdata(c, &p, EVP_PKEY_PUBLIC_KEY, params) > 0;
  EVP_PKEY_CTX_free(c);
  OSSL_PARAM_free(params);
  OSSL_PARAM_BLD_free(b);
  BN_free(bn);
  BN_free(be);
  if (!ok)
    throw std::runtime_error("RSA import");
  return p;
}
void publicWire(Key &k, Bytes wire) {
  Reader r{wire.data(), wire.size()};
  std::string kind = text(r.str());
  if (kind == "ssh-ed25519") {
    auto p = r.str();
    if (p.size() != 32 || r.n)
      throw std::runtime_error("Ed25519 public");
    k.p = EVP_PKEY_new_raw_public_key(EVP_PKEY_ED25519, nullptr, p.data(),
                                      p.size());
  } else if (kind == "ssh-rsa") {
    auto e = r.str(), n = r.str();
    if (r.n)
      throw std::runtime_error("RSA trailing");
    k.p = rsaKey(n, e);
    k.rsa = true;
  } else
    throw std::runtime_error("unsupported key");
  if (!k.p)
    throw std::runtime_error("public import");
  k.wire = std::move(wire);
}
Secret hkdf(const unsigned char *key, size_t kl, const unsigned char *salt,
            size_t sl, const char *label) {
  unsigned char empty = 0;
  if (!key)
    key = &empty;
  if (!salt)
    salt = &empty;
  Secret out(32);
  EVP_PKEY_CTX *c = EVP_PKEY_CTX_new_id(EVP_PKEY_HKDF, nullptr);
  size_t n = out.size();
  int ok = c && EVP_PKEY_derive_init(c) > 0 &&
           EVP_PKEY_CTX_set_hkdf_md(c, EVP_sha256()) > 0 &&
           EVP_PKEY_CTX_set1_hkdf_salt(c, salt, int(sl)) > 0 &&
           EVP_PKEY_CTX_set1_hkdf_key(c, key, int(kl)) > 0 &&
           EVP_PKEY_CTX_add1_hkdf_info(
               c, reinterpret_cast<const unsigned char *>(label),
               int(strlen(label))) > 0 &&
           EVP_PKEY_derive(c, out.data(), &n) > 0;
  EVP_PKEY_CTX_free(c);
  if (!ok)
    throw std::runtime_error("HKDF");
  return out;
}
const char *edLabel = "age-encryption.org/v1/ssh-ed25519",
           *rsaLabel = "age-encryption.org/v1/ssh-rsa";
Bytes chacha(bool enc, const Bytes &key, const unsigned char *in, size_t n) {
  if (!enc && n < 16)
    throw std::runtime_error("short tag");
  Secret out(n + 16);
  unsigned char nonce[12] = {};
  EVP_CIPHER_CTX *c = EVP_CIPHER_CTX_new();
  int l = 0, total = 0;
  int ok = c && EVP_CipherInit_ex(c, EVP_chacha20_poly1305(), nullptr,
                                  key.data(), nonce, enc) > 0;
  if (ok && !enc)
    ok = EVP_CIPHER_CTX_ctrl(c, EVP_CTRL_AEAD_SET_TAG, 16,
                             const_cast<unsigned char *>(in + n - 16)) > 0;
  if (ok)
    ok = EVP_CipherUpdate(c, out.data(), &l, in, int(enc ? n : n - 16)) > 0;
  total = l;
  if (ok)
    ok = EVP_CipherFinal_ex(c, out.data() + total, &l) > 0;
  total += l;
  if (ok && enc) {
    ok = EVP_CIPHER_CTX_ctrl(c, EVP_CTRL_AEAD_GET_TAG, 16, out.data() + total) >
         0;
    total += 16;
  }
  EVP_CIPHER_CTX_free(c);
  if (!ok)
    throw std::runtime_error("authentication");
  return Bytes(out.begin(), out.begin() + total);
}
Bytes rsaCrypt(Key &k, bool enc, const unsigned char *in, size_t n) {
  EVP_PKEY_CTX *c = EVP_PKEY_CTX_new(k.p, nullptr);
  size_t len = 0;
  int ok = c &&
           (enc ? EVP_PKEY_encrypt_init(c) : EVP_PKEY_decrypt_init(c)) > 0 &&
           EVP_PKEY_CTX_set_rsa_padding(c, RSA_PKCS1_OAEP_PADDING) > 0 &&
           EVP_PKEY_CTX_set_rsa_oaep_md(c, EVP_sha256()) > 0 &&
           EVP_PKEY_CTX_set_rsa_mgf1_md(c, EVP_sha256()) > 0;
  void *label = OPENSSL_memdup(rsaLabel, strlen(rsaLabel));
  if (!label)
    ok = 0;
  else if (!ok || EVP_PKEY_CTX_set0_rsa_oaep_label(
                      c, label, int(strlen(rsaLabel))) <= 0) {
    OPENSSL_free(label);
    ok = 0;
  }
  if (ok)
    ok = (enc ? EVP_PKEY_encrypt(c, nullptr, &len, in, n)
              : EVP_PKEY_decrypt(c, nullptr, &len, in, n)) > 0;
  Secret out(len);
  if (ok)
    ok = (enc ? EVP_PKEY_encrypt(c, out.data(), &len, in, n)
              : EVP_PKEY_decrypt(c, out.data(), &len, in, n)) > 0;
  EVP_PKEY_CTX_free(c);
  if (!ok)
    throw std::runtime_error("OAEP");
  return Bytes(out.begin(), out.begin() + len);
}
bool copy(const Bytes &b, unsigned char *out, size_t cap, size_t *w) {
  if (b.size() > cap || (!b.empty() && !out))
    return false;
  if (!b.empty())
    memcpy(out, b.data(), b.size());
  *w = b.size();
  return true;
}
} // namespace
extern "C" void *kyrin_ssh_public(const uint8_t *in, size_t n) {
  try {
    if (!in || !n || n > 65536)
      return nullptr;
    std::string s(reinterpret_cast<const char *>(in), n);
    if (s.find('\0') != std::string::npos)
      return nullptr;
    size_t start = s.find_first_not_of(" \t\r\n");
    if (start == std::string::npos)
      return nullptr;
    s = s.substr(start);
    size_t end = s.find_first_of(" \t");
    if (end == std::string::npos)
      return nullptr;
    std::string kind = s.substr(0, end);
    size_t b = s.find_first_not_of(" \t", end);
    if (b == std::string::npos)
      return nullptr;
    end = s.find_first_of(" \t\r\n", b);
    std::string encoded = s.substr(b, end == std::string::npos ? end : end - b);
    if (end != std::string::npos) {
      size_t nl = s.find('\n', end);
      if (nl != std::string::npos &&
          s.find_first_not_of(" \t\r\n", nl) != std::string::npos)
        return nullptr;
    }
    auto k = std::make_unique<Key>();
    publicWire(*k, decode(encoded));
    Reader r{k->wire.data(), k->wire.size()};
    if (text(r.str()) != kind)
      return nullptr;
    return k.release();
  } catch (...) {
    return nullptr;
  }
}
#ifndef __EMSCRIPTEN__
// libssh 0.10 imports Ed25519 PKCS#8 but cannot export its public key.
static bool importEdPKCS8(Key &k, const SecretString &pem) {
  const char begin[] = "-----BEGIN PRIVATE KEY-----";
  const char end[] = "-----END PRIVATE KEY-----";
  const size_t first = sizeof(begin) - 1;
  const size_t last = pem.find(end, first);
  if (pem.compare(0, first, begin) || last == std::string::npos ||
      pem.find_first_not_of(" \t\r\n", last + sizeof(end) - 1) != std::string::npos)
    return false;
  SecretString encoded;
  encoded.reserve(last - first);
  for (size_t i = first; i < last; i++)
    if (pem[i] != '\n' && pem[i] != '\r')
      encoded += pem[i];
  if (encoded.empty())
    return false;
  auto decoded = decode(encoded);
  Secret der(decoded.begin(), decoded.end());
  sodium_memzero(decoded.data(), decoded.size());
  const unsigned char *cursor = der.data();
  std::unique_ptr<PKCS8_PRIV_KEY_INFO, decltype(&PKCS8_PRIV_KEY_INFO_free)>
      info(d2i_PKCS8_PRIV_KEY_INFO(nullptr, &cursor, long(der.size())),
           PKCS8_PRIV_KEY_INFO_free);
  if (!info || cursor != der.data() + der.size())
    return false;

  std::unique_ptr<EVP_PKEY, decltype(&EVP_PKEY_free)>
      priv(EVP_PKCS82PKEY(info.get()), EVP_PKEY_free);
  Secret seed(32);
  size_t length = seed.size();
  if (!priv || EVP_PKEY_base_id(priv.get()) != EVP_PKEY_ED25519 ||
      EVP_PKEY_get_raw_private_key(priv.get(), seed.data(), &length) != 1 ||
      length != seed.size())
    return false;
  k.ed.resize(64);
  unsigned char publicKey[32], derived[32];
  length = sizeof(publicKey);
  if (EVP_PKEY_get_raw_public_key(priv.get(), publicKey, &length) != 1 ||
      length != sizeof(publicKey) ||
      crypto_sign_seed_keypair(derived, k.ed.data(), seed.data()) != 0 ||
      memcmp(publicKey, derived, sizeof(publicKey)))
    return false;
  const char type[] = "ssh-ed25519";
  k.wire = {0, 0, 0, sizeof(type) - 1};
  k.wire.insert(k.wire.end(), type, type + sizeof(type) - 1);
  k.wire.insert(k.wire.end(), {0, 0, 0, sizeof(publicKey)});
  k.wire.insert(k.wire.end(), publicKey, publicKey + sizeof(publicKey));
  k.p = priv.release();
  return true;
}
#endif

static void *importPrivate(const uint8_t *in, size_t n, const uint8_t *pass,
                           size_t pn, uint8_t *rsaWire, size_t rsaWireCap,
                           size_t *rsaWireLen) {
  if (rsaWireLen)
    *rsaWireLen = 0;
  try {
    if (!in || n == 0 || n > 1 << 20 || (pn && !pass) || pn == SIZE_MAX)
      return nullptr;
    SecretString pem(reinterpret_cast<const char *>(in), n);
    Secret password(pn + 1);
    if (pn)
      memcpy(password.data(), pass, pn);
    if (pem.find('\0') != std::string::npos || (pn && memchr(pass, 0, pn)))
      return nullptr;
    ssh_key imported = nullptr;
    if (ssh_pki_import_privkey_base64(pem.c_str(),
                                      reinterpret_cast<char *>(password.data()),
                                      nullptr, nullptr, &imported) != SSH_OK)
      return nullptr;
    std::unique_ptr<std::remove_pointer_t<ssh_key>, decltype(&ssh_key_free)>
        owner(imported, ssh_key_free);
    char *pub = nullptr;
    if (ssh_pki_export_pubkey_base64(imported, &pub) != SSH_OK) {
#ifndef __EMSCRIPTEN__
      if (!pn && ssh_key_type(imported) == SSH_KEYTYPE_ED25519) {
        auto k = std::make_unique<Key>();
        if (importEdPKCS8(*k, pem))
          return k.release();
      }
#endif
      return nullptr;
    }
    std::string pubtext(pub);
    ssh_string_free_char(pub);
    auto k = std::make_unique<Key>();
    publicWire(*k, decode(pubtext));
    char *raw = nullptr;
    if (ssh_pki_export_privkey_base64(imported, nullptr, nullptr, nullptr,
                                      &raw) != SSH_OK) {
      if (k->rsa && rsaWireLen)
        copy(k->wire, rsaWire, rsaWireCap, rsaWireLen);
      return nullptr;
    }
    Secret secret(strlen(raw));
    memcpy(secret.data(), raw, secret.size());
    sodium_memzero(raw, secret.size());
    ssh_string_free_char(raw);
    EVP_PKEY *priv = nullptr;
    BIO *bio = BIO_new_mem_buf(secret.data(), int(secret.size()));
    if (bio) {
      priv = PEM_read_bio_PrivateKey(bio, nullptr, nullptr, nullptr);
      BIO_free(bio);
    }
    if (!priv && !k->rsa) {
      SecretString s(secret.begin(), secret.end());
      size_t b = s.find('\n'), e = s.find("-----END");
      if (b == std::string::npos || e == std::string::npos)
        return nullptr;
      SecretString enc;
      enc.reserve(secret.size());
      for (size_t j = b; j < e; j++)
        if (s[j] != '\n' && s[j] != '\r')
          enc += s[j];
      auto decoded = decode(enc);
      Secret blob(decoded.begin(), decoded.end());
      sodium_memzero(decoded.data(), decoded.size());
      const char magic[] = "openssh-key-v1";
      if (blob.size() < sizeof(magic) ||
          memcmp(blob.data(), magic, sizeof(magic)))
        return nullptr;
      Reader r{blob.data() + sizeof(magic), blob.size() - sizeof(magic)};
      if (text(r.str()) != "none" || text(r.str()) != "none")
        return nullptr;
      r.str();
      if (r.n < 4 || r.p[0] || r.p[1] || r.p[2] || r.p[3] != 1)
        return nullptr;
      r.p += 4;
      r.n -= 4;
      r.str();
      auto block = r.str();
      Secret clear(block.begin(), block.end());
      sodium_memzero(block.data(), block.size());
      if (clear.size() < 8 || memcmp(clear.data(), clear.data() + 4, 4))
        return nullptr;
      Reader d{clear.data() + 8, clear.size() - 8};
      if (text(d.str()) != "ssh-ed25519")
        return nullptr;
      auto ep = d.str();
      auto rawsk = d.str();
      Secret sk(rawsk.begin(), rawsk.end());
      sodium_memzero(rawsk.data(), rawsk.size());
      if (ep.size() != 32 || sk.size() != 64)
        return nullptr;
      k->ed.assign(sk.begin(), sk.end());
      priv = EVP_PKEY_new_raw_private_key(EVP_PKEY_ED25519, nullptr,
                                          k->ed.data(), 32);
      sodium_memzero(s.data(), s.size());
      sodium_memzero(enc.data(), enc.size());
    }
    if (!priv)
      return nullptr;
    if (k->rsa && (EVP_PKEY_base_id(priv) != EVP_PKEY_RSA ||
                   EVP_PKEY_get_bits(priv) < 2048)) {
      EVP_PKEY_free(priv);
      return nullptr;
    }
    if (!k->rsa && k->ed.empty()) {
      size_t l = 32;
      Secret seed(32);
      if (EVP_PKEY_get_raw_private_key(priv, seed.data(), &l) <= 0 || l != 32) {
        EVP_PKEY_free(priv);
        return nullptr;
      }
      k->ed.resize(64);
      unsigned char pk[32];
      crypto_sign_seed_keypair(pk, k->ed.data(), seed.data());
    }
    if (EVP_PKEY_eq(k->p, priv) != 1) {
      EVP_PKEY_free(priv);
      return nullptr;
    }
    EVP_PKEY_free(k->p);
    k->p = priv;
    return k.release();
  } catch (...) {
    return nullptr;
  }
}
extern "C" void *kyrin_ssh_private(const uint8_t *in, size_t n,
                                   const uint8_t *pass, size_t pn) {
  return importPrivate(in, n, pass, pn, nullptr, 0, nullptr);
}
#ifndef __EMSCRIPTEN__
extern "C" void *kyrin_ssh_private_native(
    const uint8_t *in, size_t n, const uint8_t *pass, size_t pn,
    uint8_t *rsaWire, size_t rsaWireCap, size_t *rsaWireLen) {
  return importPrivate(in, n, pass, pn, rsaWire, rsaWireCap, rsaWireLen);
}
#endif
extern "C" void kyrin_ssh_free(void *p) { delete static_cast<Key *>(p); }
extern "C" int kyrin_ssh_wire(void *p, uint8_t *out, size_t cap, size_t *w) {
  if (w)
    *w = 0;
  if (!p || !w)
    return 0;
  return copy(static_cast<Key *>(p)->wire, out, cap, w);
}
extern "C" int kyrin_ssh_sign(void *p, const char *alg, const uint8_t *in,
                              size_t n, uint8_t *out, size_t cap, size_t *w) {
  if (w)
    *w = 0;
  try {
    if (!p || !alg || !w || (n && !in) || n > 2 << 20)
      return 0;
    auto &k = *static_cast<Key *>(p);
    const EVP_MD *md = nullptr;
    if (k.rsa) {
      if (!strcmp(alg, "rsa-sha2-512"))
        md = EVP_sha512();
      else if (!strcmp(alg, "rsa-sha2-256"))
        md = EVP_sha256();
      else
        return 0;
    } else if (strcmp(alg, "ssh-ed25519"))
      return 0;
    EVP_MD_CTX *c = EVP_MD_CTX_new();
    size_t l = 0;
    int ok = c && EVP_DigestSignInit(c, nullptr, md, nullptr, k.p) > 0 &&
             EVP_DigestSign(c, nullptr, &l, in, n) > 0;
    Bytes sig(l);
    if (ok)
      ok = EVP_DigestSign(c, sig.data(), &l, in, n) > 0;
    EVP_MD_CTX_free(c);
    sig.resize(l);
    return ok && copy(sig, out, cap, w);
  } catch (...) {
    return 0;
  }
}
extern "C" int kyrin_ssh_verify(void *p, const char *alg, const uint8_t *in,
                                size_t n, const uint8_t *signature, size_t sn) {
  try {
    if (!p || !alg || (n && !in) || n > 2 << 20 || !signature ||
        !sn || sn > 16384)
      return 0;
    auto &k = *static_cast<Key *>(p);
    const EVP_MD *md = nullptr;
    Bytes padded;
    if (k.rsa) {
      if (!strcmp(alg, "rsa-sha2-512"))
        md = EVP_sha512();
      else if (!strcmp(alg, "rsa-sha2-256"))
        md = EVP_sha256();
      else
        return 0;
      // Preserve Go SSH compatibility for omitted leading zero octets.
      const int size = EVP_PKEY_get_size(k.p);
      if (size <= 0 || size > 16384 || sn > size_t(size))
        return 0;
      if (sn < size_t(size)) {
        padded.resize(size);
        std::copy(signature, signature + sn, padded.end() - sn);
        signature = padded.data();
        sn = padded.size();
      }
    } else if (strcmp(alg, "ssh-ed25519") || sn != 64)
      return 0;
    std::unique_ptr<EVP_MD_CTX, decltype(&EVP_MD_CTX_free)> c(
        EVP_MD_CTX_new(), EVP_MD_CTX_free);
    EVP_PKEY_CTX *pk = nullptr;
    if (!c || EVP_DigestVerifyInit(c.get(), &pk, md, nullptr, k.p) <= 0)
      return 0;
    if (k.rsa && EVP_PKEY_CTX_set_rsa_padding(pk, RSA_PKCS1_PADDING) <= 0)
      return 0;
    return EVP_DigestVerify(c.get(), signature, sn, in, n) == 1;
  } catch (...) {
    return 0;
  }
}
extern "C" int kyrin_ssh_wrap(void *p, const uint8_t *in, size_t n,
                              uint8_t *out, size_t cap, size_t *w, uint8_t *ep,
                              size_t ec) {
  if (w)
    *w = 0;
  try {
    if (!p || !w || (n && !in) || n > 4096)
      return 0;
    auto &k = *static_cast<Key *>(p);
    if (k.rsa)
      return copy(rsaCrypt(k, true, in, n), out, cap, w);
    if (ec < 32 || !ep)
      return 0;
    Reader r{k.wire.data(), k.wire.size()};
    r.str();
    auto ed = r.str();
    unsigned char their[32], pub[32];
    if (crypto_sign_ed25519_pk_to_curve25519(their, ed.data()))
      return 0;
    Secret scalar(32), shared(32), tweaked(32);
    randombytes_buf(scalar.data(), 32);
    crypto_scalarmult_curve25519_base(pub, scalar.data());
    if (crypto_scalarmult_curve25519(shared.data(), scalar.data(), their))
      return 0;
    auto tweak = hkdf(nullptr, 0, k.wire.data(), k.wire.size(), edLabel);
    // Some libsodium implementations require disjoint input and output.
    if (crypto_scalarmult_curve25519(tweaked.data(), tweak.data(),
                                     shared.data()))
      return 0;
    Bytes salt(pub, pub + 32);
    salt.insert(salt.end(), their, their + 32);
    auto wrapping = hkdf(tweaked.data(), 32, salt.data(), salt.size(), edLabel);
    auto sealed = chacha(true, wrapping, in, n);
    sodium_memzero(wrapping.data(), wrapping.size());
    sodium_memzero(tweak.data(), tweak.size());
    if (!copy(sealed, out, cap, w))
      return 0;
    memcpy(ep, pub, 32);
    return 1;
  } catch (...) {
    return 0;
  }
}
extern "C" int kyrin_ssh_unwrap(void *p, const uint8_t *ep, size_t en,
                                const uint8_t *in, size_t n, uint8_t *out,
                                size_t cap, size_t *w) {
  if (w)
    *w = 0;
  try {
    if (!p || !w || (n && !in) || (en && !ep) || n > 8192)
      return 0;
    auto &k = *static_cast<Key *>(p);
    Bytes plain;
    if (k.rsa)
      plain = rsaCrypt(k, false, in, n);
    else {
      if (en != 32 || k.ed.size() != 64)
        return 0;
      Secret scalar(32), shared(32), tweaked(32);
      unsigned char pub[32];
      if (crypto_sign_ed25519_sk_to_curve25519(scalar.data(), k.ed.data()))
        return 0;
      crypto_scalarmult_curve25519_base(pub, scalar.data());
      if (crypto_scalarmult_curve25519(shared.data(), scalar.data(), ep))
        return 0;
      auto tweak = hkdf(nullptr, 0, k.wire.data(), k.wire.size(), edLabel);
      if (crypto_scalarmult_curve25519(tweaked.data(), tweak.data(),
                                       shared.data()))
        return 0;
      Bytes salt(ep, ep + 32);
      salt.insert(salt.end(), pub, pub + 32);
      auto wrapping =
          hkdf(tweaked.data(), 32, salt.data(), salt.size(), edLabel);
      plain = chacha(false, wrapping, in, n);
      sodium_memzero(wrapping.data(), wrapping.size());
      sodium_memzero(tweak.data(), tweak.size());
    }
    int ok = copy(plain, out, cap, w);
    sodium_memzero(plain.data(), plain.size());
    return ok;
  } catch (...) {
    return 0;
  }
}
