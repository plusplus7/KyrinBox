// Standalone native ABI tests: ephemeral fixtures, no user key files.
#include "kernel.h"
#include <algorithm>
#include <array>
#include <cassert>
#include <cstring>
#include <iostream>
#include <memory>
#include <openssl/evp.h>
#include <openssl/pem.h>
#include <openssl/rsa.h>
#include <string>
#include <vector>

using Bytes = std::vector<uint8_t>;
struct Key {
  void *p;
  ~Key() { kyrin_ssh_free(p); }
};
std::string fixture(bool rsa = false) {
  std::array<uint8_t, 32> seed{};
  for (size_t n = 0; n < seed.size(); ++n)
    seed[n] = uint8_t(n + 1);
  EVP_PKEY *k = EVP_PKEY_new_raw_private_key(EVP_PKEY_ED25519, nullptr,
                                             seed.data(), seed.size());
  if (rsa) {
    EVP_PKEY_free(k);
    k = nullptr;
    EVP_PKEY_CTX *c = EVP_PKEY_CTX_new_id(EVP_PKEY_RSA, nullptr);
    assert(c && EVP_PKEY_keygen_init(c) > 0 &&
           EVP_PKEY_CTX_set_rsa_keygen_bits(c, 2048) > 0 &&
           EVP_PKEY_keygen(c, &k) > 0);
    EVP_PKEY_CTX_free(c);
  }
  BIO *b = BIO_new(BIO_s_mem());
  assert(k && b &&
         PEM_write_bio_PrivateKey(b, k, nullptr, nullptr, 0, nullptr,
                                  nullptr) == 1);
  char *data = nullptr;
  long n = BIO_get_mem_data(b, &data);
  std::string pem(data, size_t(n));
  BIO_free(b);
  EVP_PKEY_free(k);
  return pem;
}
std::string publicText(void *key, const std::string &type = "ssh-ed25519") {
  Bytes wire(16384);
  size_t n = 0;
  assert(kyrin_ssh_wire(key, wire.data(), wire.size(), &n) == 1);
  std::string encoded(4 * ((n + 2) / 3), '\0');
  int size = EVP_EncodeBlock(reinterpret_cast<unsigned char *>(encoded.data()),
                             wire.data(), int(n));
  assert(size > 0);
  encoded.resize(size);
  return type + " " + encoded + " native-abi-fixture\n";
}
void checkVerification(void *key, void *publicKey, const char *algorithm) {
  const uint8_t message[] = "verification-fixture";
  Bytes signature(16384);
  size_t n = 0;
  assert(kyrin_ssh_sign(key, algorithm, message, sizeof(message),
                        signature.data(), signature.size(), &n));
  signature.resize(n);
  assert(kyrin_ssh_verify(publicKey, algorithm, message, sizeof(message),
                          signature.data(), signature.size()));
  assert(!kyrin_ssh_verify(nullptr, algorithm, message, sizeof(message),
                           signature.data(), signature.size()));
  assert(!kyrin_ssh_verify(publicKey, nullptr, message, sizeof(message),
                           signature.data(), signature.size()));
  assert(!kyrin_ssh_verify(publicKey, "ssh-rsa", message, sizeof(message),
                           signature.data(), signature.size()));
  assert(!kyrin_ssh_verify(publicKey, algorithm, nullptr, 1,
                           signature.data(), signature.size()));
  assert(!kyrin_ssh_verify(publicKey, algorithm, message, (2 << 20) + 1,
                           signature.data(), signature.size()));
  assert(!kyrin_ssh_verify(publicKey, algorithm, message, sizeof(message),
                           nullptr, 1));
  assert(!kyrin_ssh_verify(publicKey, algorithm, message, sizeof(message),
                           signature.data(), 0));
  assert(!kyrin_ssh_verify(publicKey, algorithm, message, sizeof(message),
                           signature.data(), 16385));
  signature[0] ^= 1;
  assert(!kyrin_ssh_verify(publicKey, algorithm, message, sizeof(message),
                           signature.data(), signature.size()));
}
int main() {
  const auto pem = fixture();
  Key key{kyrin_ssh_private(reinterpret_cast<const uint8_t *>(pem.data()),
                            pem.size(), nullptr, 0)};
  assert(key.p);
  const auto pub = publicText(key.p);
  Key recipient{kyrin_ssh_public(reinterpret_cast<const uint8_t *>(pub.data()),
                                 pub.size())};
  assert(recipient.p);
  checkVerification(key.p, recipient.p, "ssh-ed25519");
  const uint8_t bad[] = {0xff, 0, 1};
  assert(!kyrin_ssh_private(nullptr, 1, nullptr, 0));
  assert(!kyrin_ssh_private(bad, 0, nullptr, 0));
  assert(!kyrin_ssh_private(bad, (1 << 20) + 1, nullptr, 0));
  assert(!kyrin_ssh_private(bad, sizeof(bad), nullptr, 0));
  assert(!kyrin_ssh_private(reinterpret_cast<const uint8_t *>(pem.data()),
                            pem.size(), nullptr, 1));
  const uint8_t binaryPass[] = {'a', 0, 'b'};
  assert(!kyrin_ssh_private(reinterpret_cast<const uint8_t *>(pem.data()),
                            pem.size(), binaryPass, sizeof(binaryPass)));
  assert(!kyrin_ssh_public(nullptr, 1));
  assert(!kyrin_ssh_public(bad, 0));
  assert(!kyrin_ssh_public(bad, 65537));
  assert(!kyrin_ssh_public(bad, sizeof(bad)));
  for (const auto &s : std::vector<std::string>{
           "restrict " + pub, pub + pub, "ssh-ed25519 !!!!", "ssh-rsa AAAA"}) {
    Key invalid{kyrin_ssh_public(reinterpret_cast<const uint8_t *>(s.data()),
                                 s.size())};
    assert(!invalid.p);
  }
  Bytes out(16384, 0xa5), ep(32, 0xa5);
  size_t written = 77;
  auto unchanged = [&] {
    assert(written == 0);
    assert(std::all_of(out.begin(), out.end(),
                       [](uint8_t c) { return c == 0xa5; }));
    assert(
        std::all_of(ep.begin(), ep.end(), [](uint8_t c) { return c == 0xa5; }));
    written = 77;
  };
  assert(!kyrin_ssh_wire(nullptr, out.data(), out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_wire(key.p, out.data(), 0, &written));
  unchanged();
  assert(!kyrin_ssh_wire(key.p, nullptr, out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_wire(key.p, out.data(), out.size(), nullptr));
  const uint8_t message[] = "message";
  assert(!kyrin_ssh_sign(nullptr, "ssh-ed25519", message, 7, out.data(),
                         out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_sign(key.p, nullptr, message, 7, out.data(), out.size(),
                         &written));
  unchanged();
  assert(!kyrin_ssh_sign(key.p, "ssh-rsa", message, 7, out.data(), out.size(),
                         &written));
  unchanged();
  assert(!kyrin_ssh_sign(key.p, "ssh-ed25519", nullptr, 1, out.data(),
                         out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_sign(key.p, "ssh-ed25519", bad, (2 << 20) + 1, out.data(),
                         out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_sign(key.p, "ssh-ed25519", message, 7, out.data(), 1,
                         &written));
  unchanged();
  const uint8_t fileKey[] = "0123456789abcdef";
  assert(!kyrin_ssh_wrap(nullptr, fileKey, 16, out.data(), out.size(), &written,
                         ep.data(), ep.size()));
  unchanged();
  assert(!kyrin_ssh_wrap(recipient.p, nullptr, 1, out.data(), out.size(),
                         &written, ep.data(), ep.size()));
  unchanged();
  assert(!kyrin_ssh_wrap(recipient.p, bad, 4097, out.data(), out.size(),
                         &written, ep.data(), ep.size()));
  unchanged();
  assert(!kyrin_ssh_wrap(recipient.p, fileKey, 16, out.data(), out.size(),
                         &written, ep.data(), 31));
  unchanged();
  assert(!kyrin_ssh_wrap(recipient.p, fileKey, 16, out.data(), 1, &written,
                         ep.data(), ep.size()));
  unchanged();
  Bytes sealed(128), ephemeral(32);
  size_t sealedSize = 0;
  assert(kyrin_ssh_wrap(recipient.p, fileKey, 16, sealed.data(), sealed.size(),
                        &sealedSize, ephemeral.data(), ephemeral.size()));
  sealed.resize(sealedSize);
  assert(!kyrin_ssh_unwrap(nullptr, ephemeral.data(), 32, sealed.data(),
                           sealed.size(), out.data(), out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_unwrap(key.p, nullptr, 32, sealed.data(), sealed.size(),
                           out.data(), out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_unwrap(key.p, ephemeral.data(), 31, sealed.data(),
                           sealed.size(), out.data(), out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_unwrap(key.p, ephemeral.data(), 32, nullptr, 1, out.data(),
                           out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_unwrap(key.p, ephemeral.data(), 32, bad, 8193, out.data(),
                           out.size(), &written));
  unchanged();
  assert(!kyrin_ssh_unwrap(key.p, ephemeral.data(), 32, sealed.data(),
                           sealed.size(), out.data(), 1, &written));
  unchanged();
  assert(!kyrin_ssh_unwrap(key.p, ephemeral.data(), 32, sealed.data(), 15,
                           out.data(), out.size(), &written));
  unchanged();
  auto corrupt = sealed;
  corrupt.back() ^= 1;
  assert(!kyrin_ssh_unwrap(key.p, ephemeral.data(), 32, corrupt.data(),
                           corrupt.size(), out.data(), out.size(), &written));
  unchanged();
  Bytes zero(32);
  assert(!kyrin_ssh_unwrap(key.p, zero.data(), 32, sealed.data(), sealed.size(),
                           out.data(), out.size(), &written));
  unchanged();
  // A different valid private key must not authenticate the stanza.
  auto otherPem =
      pem; // Generate a distinct key by replacing the base64 body via EVP.
  std::array<uint8_t, 32> otherSeed{};
  otherSeed.fill(0x77);
  EVP_PKEY *otherKey = EVP_PKEY_new_raw_private_key(
      EVP_PKEY_ED25519, nullptr, otherSeed.data(), otherSeed.size());
  BIO *otherBio = BIO_new(BIO_s_mem());
  assert(otherKey && otherBio &&
         PEM_write_bio_PrivateKey(otherBio, otherKey, nullptr, nullptr, 0,
                                  nullptr, nullptr));
  char *otherData = nullptr;
  long otherSize = BIO_get_mem_data(otherBio, &otherData);
  otherPem.assign(otherData, size_t(otherSize));
  BIO_free(otherBio);
  EVP_PKEY_free(otherKey);
  Key wrong{
      kyrin_ssh_private(reinterpret_cast<const uint8_t *>(otherPem.data()),
                        otherPem.size(), nullptr, 0)};
  assert(wrong.p);
  assert(!kyrin_ssh_unwrap(wrong.p, ephemeral.data(), 32, sealed.data(),
                           sealed.size(), out.data(), out.size(), &written));
  unchanged();
  assert(kyrin_ssh_unwrap(key.p, ephemeral.data(), 32, sealed.data(),
                          sealed.size(), out.data(), out.size(), &written));
  assert(written == 16 && !memcmp(out.data(), fileKey, 16));
  assert(kyrin_ssh_sign(key.p, "ssh-ed25519", message, 7, out.data(),
                        out.size(), &written));
  assert(written == 64);
  const auto rsaPem = fixture(true);
  Key rsa{kyrin_ssh_private(reinterpret_cast<const uint8_t *>(rsaPem.data()),
                            rsaPem.size(), nullptr, 0)};
  assert(rsa.p);
  const auto rsaPub = publicText(rsa.p, "ssh-rsa");
  Key rsaRecipient{kyrin_ssh_public(
      reinterpret_cast<const uint8_t *>(rsaPub.data()), rsaPub.size())};
  assert(rsaRecipient.p);
  out.assign(out.size(), 0xa5);
  written = 77;
  assert(!kyrin_ssh_sign(rsa.p, "ssh-rsa", message, 7, out.data(), out.size(),
                         &written));
  unchanged();
  assert(!kyrin_ssh_sign(rsa.p, "rsa-sha2-512", message, 7, out.data(), 1,
                         &written));
  unchanged();
  assert(!kyrin_ssh_wrap(rsaRecipient.p, fileKey, 16, out.data(), 1, &written,
                         nullptr, 0));
  unchanged();
  checkVerification(rsa.p, rsaRecipient.p, "rsa-sha2-512");
  checkVerification(rsa.p, rsaRecipient.p, "rsa-sha2-256");
  Bytes rsaSealed(512);
  size_t rsaSize = 0;
  assert(kyrin_ssh_wrap(rsaRecipient.p, fileKey, 16, rsaSealed.data(),
                        rsaSealed.size(), &rsaSize, nullptr, 0));
  rsaSealed.resize(rsaSize);
  auto rsaCorrupt = rsaSealed;
  rsaCorrupt.back() ^= 1;
  assert(!kyrin_ssh_unwrap(rsa.p, nullptr, 0, rsaCorrupt.data(),
                           rsaCorrupt.size(), out.data(), out.size(),
                           &written));
  unchanged();
  assert(!kyrin_ssh_unwrap(rsa.p, nullptr, 0, rsaSealed.data(),
                           rsaSealed.size(), out.data(), 1, &written));
  unchanged();
  const auto wrongRsaPem = fixture(true);
  Key wrongRsa{
      kyrin_ssh_private(reinterpret_cast<const uint8_t *>(wrongRsaPem.data()),
                        wrongRsaPem.size(), nullptr, 0)};
  assert(wrongRsa.p);
  assert(!kyrin_ssh_unwrap(wrongRsa.p, nullptr, 0, rsaSealed.data(),
                           rsaSealed.size(), out.data(), out.size(), &written));
  unchanged();
  assert(kyrin_ssh_unwrap(rsa.p, nullptr, 0, rsaSealed.data(), rsaSealed.size(),
                          out.data(), out.size(), &written));
  assert(written == 16 && !memcmp(out.data(), fileKey, 16));
  assert(kyrin_ssh_sign(rsa.p, "rsa-sha2-512", message, 7, out.data(),
                        out.size(), &written));
  assert(written == 256);
  out.assign(out.size(), 0xa5);
  assert(!kyrin_ssh_sign(key.p, "ssh-ed25519", message, 7, out.data(),
                         out.size(), nullptr));
  assert(!kyrin_ssh_wrap(recipient.p, fileKey, 16, out.data(), out.size(),
                         nullptr, ep.data(), ep.size()));
  assert(!kyrin_ssh_unwrap(key.p, ephemeral.data(), 32, sealed.data(),
                           sealed.size(), out.data(), out.size(), nullptr));
  assert(
      std::all_of(out.begin(), out.end(), [](uint8_t c) { return c == 0xa5; }));
  kyrin_ssh_free(nullptr);
  std::cout << "SSH native ABI checks passed\n";
}
