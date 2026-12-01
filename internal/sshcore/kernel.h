#ifndef KYRIN_SSH_KERNEL_H
#define KYRIN_SSH_KERNEL_H
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
// Operations return 1 on success, 0 on failure. For operations with a written
// pointer, failure sets *written to zero (when non-null) and leaves every
// output byte unchanged. Inputs and outputs must refer to valid,
// non-overlapping buffers. Import returns an owned key handle or null; free
// accepts null.
void *kyrin_ssh_private(const uint8_t *, size_t, const uint8_t *, size_t);
#ifndef __EMSCRIPTEN__
// If libssh imports an RSA key but cannot export it, return its public wire
// key for the native caller to check when normalizing the private key.
void *kyrin_ssh_private_native(const uint8_t *, size_t, const uint8_t *, size_t,
                               uint8_t *, size_t, size_t *);
#endif
void *kyrin_ssh_public(const uint8_t *, size_t);
void kyrin_ssh_free(void *);
int kyrin_ssh_wire(void *, uint8_t *, size_t, size_t *);
int kyrin_ssh_sign(void *, const char *, const uint8_t *, size_t, uint8_t *,
                   size_t, size_t *);
int kyrin_ssh_verify(void *, const char *, const uint8_t *, size_t,
                     const uint8_t *, size_t);
int kyrin_ssh_wrap(void *, const uint8_t *, size_t, uint8_t *, size_t, size_t *,
                   uint8_t *, size_t);
int kyrin_ssh_unwrap(void *, const uint8_t *, size_t, const uint8_t *, size_t,
                     uint8_t *, size_t, size_t *);
#ifdef __cplusplus
}
#endif
#endif
