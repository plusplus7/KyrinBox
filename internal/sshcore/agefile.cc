//go:build cgo && !js

// Complete bounded age v1 envelopes. Format and primitive derivations follow
// https://age-encryption.org/v1 and filippo.io/age v1.3.2 internal/{format,stream}.
// This kernel uses only OpenSSL and the SSH C ABI so browser hosts can reuse it.
#include "agefile.h"
#include "kernel.h"
#include <algorithm>
#include <cstring>
#include <memory>
#include <openssl/crypto.h>
#include <openssl/evp.h>
#include <openssl/hmac.h>
#include <openssl/kdf.h>
#include <openssl/rand.h>
#include <stdexcept>
#include <string>
#include <vector>

namespace {
using Bytes = std::vector<uint8_t>;
struct Secret : Bytes {
  using Bytes::Bytes;
  ~Secret() { if (!empty()) OPENSSL_cleanse(data(), size()); }
};
void require(bool ok) { if (!ok) throw std::runtime_error("invalid age envelope"); }
std::string encode(const uint8_t *p, size_t n) {
  std::string s(4 * ((n + 2) / 3) + 1, '\0');
  int count = EVP_EncodeBlock(reinterpret_cast<uint8_t *>(s.data()), p, int(n));
  require(count >= 0);
  s.resize(size_t(count));
  while (!s.empty() && s.back() == '=') s.pop_back();
  return s;
}
Bytes decode(const std::string &s) {
  for (unsigned char c : s)
    require((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
            (c >= '0' && c <= '9') || c == '+' || c == '/');
  require(s.size() % 4 != 1);
  if (s.empty()) return {};
  std::string padded(s);
  while (padded.size() % 4) padded += '=';
  Bytes out(padded.size() / 4 * 3);
  int count = EVP_DecodeBlock(out.data(), reinterpret_cast<const uint8_t *>(padded.data()), int(padded.size()));
  require(count >= 0);
  out.resize(size_t(count) - (padded.size() - s.size()));
  require(encode(out.data(), out.size()) == s);
  return out;
}
Secret derive(const Secret &key, const uint8_t *salt, size_t saltSize, const char *label) {
  Secret out(32);
  size_t size = out.size();
  std::unique_ptr<EVP_PKEY_CTX, decltype(&EVP_PKEY_CTX_free)> ctx(
      EVP_PKEY_CTX_new_id(EVP_PKEY_HKDF, nullptr), EVP_PKEY_CTX_free);
  const uint8_t empty = 0;
  require(ctx && EVP_PKEY_derive_init(ctx.get()) > 0 &&
          EVP_PKEY_CTX_set_hkdf_md(ctx.get(), EVP_sha256()) > 0 &&
          EVP_PKEY_CTX_set1_hkdf_key(ctx.get(), key.data(), int(key.size())) > 0 &&
          EVP_PKEY_CTX_set1_hkdf_salt(ctx.get(), salt ? salt : &empty, int(saltSize)) > 0 &&
          EVP_PKEY_CTX_add1_hkdf_info(ctx.get(), reinterpret_cast<const uint8_t *>(label), int(strlen(label))) > 0 &&
          EVP_PKEY_derive(ctx.get(), out.data(), &size) > 0 && size == 32);
  return out;
}
Bytes mac(const Secret &fileKey, const std::string &header) {
  auto key = derive(fileKey, nullptr, 0, "header");
  Bytes out(32);
  unsigned int n = 0;
  require(HMAC(EVP_sha256(), key.data(), int(key.size()), reinterpret_cast<const uint8_t *>(header.data()), header.size(), out.data(), &n) && n == 32);
  return out;
}
Secret cipher(bool encrypt, const Secret &key, const uint8_t *p, size_t n) {
  require(encrypt || n >= 16);
  const size_t size = encrypt ? n : n - 16;
  Secret out(size + 16);
  uint8_t nonce[12] = {}; nonce[11] = 1; // counter zero, single final chunk
  std::unique_ptr<EVP_CIPHER_CTX, decltype(&EVP_CIPHER_CTX_free)> ctx(EVP_CIPHER_CTX_new(), EVP_CIPHER_CTX_free);
  int count = 0, tail = 0;
  require(ctx && EVP_CipherInit_ex(ctx.get(), EVP_chacha20_poly1305(), nullptr, key.data(), nonce, encrypt ? 1 : 0) > 0);
  if (!encrypt) require(EVP_CIPHER_CTX_ctrl(ctx.get(), EVP_CTRL_AEAD_SET_TAG, 16, const_cast<uint8_t *>(p + size)) > 0);
  const uint8_t empty = 0;
  require(EVP_CipherUpdate(ctx.get(), out.data(), &count, p ? p : &empty, int(size)) > 0 &&
          EVP_CipherFinal_ex(ctx.get(), out.data() + count, &tail) > 0 && size_t(count + tail) == size);
  if (encrypt) require(EVP_CIPHER_CTX_ctrl(ctx.get(), EVP_CTRL_AEAD_GET_TAG, 16, out.data() + size) > 0);
  if (!encrypt) {
    OPENSSL_cleanse(out.data() + size, 16);
    out.resize(size);
  }
  return out;
}
struct KeyInfo { std::string kind, fingerprint; };
KeyInfo keyInfo(void *key) {
  Bytes wire(16384); size_t n = 0;
  require(kyrin_ssh_wire(key, wire.data(), wire.size(), &n) == 1 && n >= 4);
  size_t size = (size_t(wire[0]) << 24) | (size_t(wire[1]) << 16) | (size_t(wire[2]) << 8) | size_t(wire[3]);
  require(size <= n - 4);
  std::string kind(wire.begin() + 4, wire.begin() + 4 + size);
  require(kind == "ssh-ed25519" || kind == "ssh-rsa");
  uint8_t digest[32]; unsigned int d = 0;
  require(EVP_Digest(wire.data(), n, digest, &d, EVP_sha256(), nullptr) == 1 && d == 32);
  return {kind, encode(digest, 4)};
}
struct Stanza { std::vector<std::string> args; Bytes body; };
std::vector<std::string> args(const std::string &line) {
  std::vector<std::string> out;
  size_t start = 0;
  while (true) {
    auto end = line.find(' ', start);
    std::string token = line.substr(start, end == std::string::npos ? end : end - start);
    require(!token.empty());
    for (unsigned char c : token) require(c >= 33 && c <= 126);
    out.push_back(std::move(token));
    require(out.size() <= 130);
    if (end == std::string::npos) return out;
    start = end + 1;
  }
}
struct Reader {
  const uint8_t *p; size_t n, offset = 0;
  std::string line() {
    size_t start = offset;
    while (offset < n && p[offset] != '\n') ++offset;
    require(offset < n);
    std::string s(reinterpret_cast<const char *>(p + start), offset - start);
    ++offset; return s;
  }
};
Bytes seal(void *key, const uint8_t *p, size_t n) {
  auto info = keyInfo(key);
  Secret fileKey(16);
  uint8_t nonce[16];
  require(RAND_bytes(fileKey.data(), 16) == 1 && RAND_bytes(nonce, 16) == 1);
  Bytes body(8192), ep(32); size_t count = 0;
  require(kyrin_ssh_wrap(key, fileKey.data(), fileKey.size(), body.data(), body.size(), &count, ep.data(), ep.size()) == 1);
  std::string header = "age-encryption.org/v1\n-> " + info.kind + " " + info.fingerprint;
  if (info.kind == "ssh-ed25519") header += " " + encode(ep.data(), ep.size());
  header += '\n';
  auto encoded = encode(body.data(), count);
  for (size_t start = 0; start < encoded.size(); start += 64) {
    header += encoded.substr(start, 64);
    if (encoded.size() - start >= 64) header += '\n';
  }
  header += "\n---";
  auto tag = mac(fileKey, header);
  header += " " + encode(tag.data(), tag.size()) + "\n";
  auto payloadKey = derive(fileKey, nonce, sizeof(nonce), "payload");
  auto payload = cipher(true, payloadKey, p, n);
  Bytes out(header.begin(), header.end());
  out.insert(out.end(), nonce, nonce + sizeof(nonce));
  out.insert(out.end(), payload.begin(), payload.end());
  require(out.size() <= 65536);
  return out;
}
Secret open(void *key, const uint8_t *p, size_t n) {
  const auto info = keyInfo(key);
  Reader reader{p, n};
  require(reader.line() == "age-encryption.org/v1");
  std::vector<Stanza> stanzas;
  Bytes tag; size_t macSize = 0;
  while (true) {
    const size_t start = reader.offset;
    auto line = reader.line();
    if (line.compare(0, 3, "---") == 0) {
      const auto tokens = args(line);
      require(tokens.size() == 2 && tokens[0] == "---");
      tag = decode(tokens[1]); require(tag.size() == 32);
      macSize = start + 3; break;
    }
    auto tokens = args(line);
    require(tokens.size() >= 2 && tokens[0] == "->" && stanzas.size() < 1024);
    Stanza stanza; stanza.args.assign(tokens.begin() + 1, tokens.end());
    while (true) {
      auto b64 = reader.line(); require(b64.size() <= 64);
      auto body = decode(b64);
      stanza.body.insert(stanza.body.end(), body.begin(), body.end());
      if (b64.size() < 64) break;
    }
    stanzas.push_back(std::move(stanza));
  }
  require(!stanzas.empty() && n - reader.offset >= 32 && n - reader.offset <= 4096 + 32);
  Secret fileKey(8192); size_t count = 0;
  bool found = false;
  for (const auto &stanza : stanzas) {
    if (stanza.args[0] != info.kind) continue;
    const bool ed = info.kind == "ssh-ed25519";
    require(stanza.args.size() == (ed ? 3u : 2u));
    Bytes ep;
    if (ed) { ep = decode(stanza.args[2]); require(ep.size() == 32); }
    if (stanza.args[1] != info.fingerprint) continue;
    if (stanza.body.size() > 8192) continue;
    if (kyrin_ssh_unwrap(key, ep.data(), ep.size(), stanza.body.data(), stanza.body.size(), fileKey.data(), fileKey.size(), &count) == 1) {
      require(count == 16);
      found = true; break;
    }
  }
  require(found);
  // Only 16 secret bytes are used; keep the full allocation cleansed on exit.
  Secret actualKey(fileKey.begin(), fileKey.begin() + 16);
  auto expected = mac(actualKey, std::string(reinterpret_cast<const char *>(p), macSize));
  require(CRYPTO_memcmp(expected.data(), tag.data(), 32) == 0);
  const uint8_t *nonce = p + reader.offset;
  auto payloadKey = derive(actualKey, nonce, 16, "payload");
  return cipher(false, payloadKey, nonce + 16, n - reader.offset - 16);
}
} // namespace

extern "C" int kyrin_age_seal(void *key, const uint8_t *p, size_t n, uint8_t *out, size_t capacity, size_t *written) {
  if (written) *written = 0;
  if (!key || (!p && n) || n > 4096 || !out || !written) return 0;
  try {
    auto result = seal(key, p, n);
    if (capacity < result.size()) return 0;
    memcpy(out, result.data(), result.size()); *written = result.size(); return 1;
  } catch (...) { return 0; }
}
extern "C" int kyrin_age_open(void *key, const uint8_t *p, size_t n, uint8_t *out, size_t capacity, size_t *written) {
  if (written) *written = 0;
  if (!key || !p || n > 65536 || !out || !written) return 0;
  try {
    auto result = open(key, p, n);
    const size_t size = result.size();
    if (capacity < size) return 0;
    if (size) memcpy(out, result.data(), size);
    *written = size; return 1;
  } catch (...) { return 0; }
}
