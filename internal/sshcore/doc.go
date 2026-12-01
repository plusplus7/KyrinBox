// Package sshcore preserves existing SSH signatures and complete age key envelopes.
//
// Native cgo builds use libssh to decode OpenSSH/PEM private keys (including
// encrypted OpenSSH bcrypt keys), OpenSSL EVP for Ed25519/RSA signing/verification,
// RSA-OAEP, HKDF and ChaCha20-Poly1305, and libsodium for audited Ed25519/X25519
// conversion and scalar multiplication. C++ never shells out to ssh-keygen.
//
// Native and browser C++ kernels own bounded complete age envelope framing,
// header authentication and final payload encryption (4096-byte key metadata,
// not general streaming files). Go SSH supplies public-key API objects and
// detects CLI passphrase prompts. Browser WASM reuses the same kernels through
// worker-local handles. Native builds without cgo and the aeadcompat WASM test
// target use an explicit Go adapter. Both C++ targets also use that adapter for embedded-NUL passphrases,
// because libssh's public import API accepts C strings. The C API rejects NUL
// passphrases instead of truncating them. SignerBackend identifies factory output.
//
// Native builds require a C++17 compiler and pkg-config modules libcrypto,
// libssh and libsodium. On macOS: brew install openssl@3 libssh libsodium, then
// set PKG_CONFIG_PATH=/opt/homebrew/opt/openssl@3/lib/pkgconfig. On Debian-based
// Linux: install build-essential pkg-config libssl-dev libssh-dev libsodium-dev.
// The server's CGO_ENABLED=0 container remains independent of these libraries.
package sshcore
