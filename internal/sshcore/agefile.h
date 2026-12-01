#ifndef KYRIN_AGEFILE_H
#define KYRIN_AGEFILE_H
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
// Bounded complete age v1 files for app key envelopes only, not a general
// streaming API. Seal takes at most 4096 plaintext bytes and one SSH recipient;
// Open accepts at most 65536 bytes and authenticates a single final chunk of at
// most 4096 plaintext bytes, with standard multi-recipient header support.
// Handles are kyrin_ssh key handles. Buffers must be valid and non-overlapping.
// Return 1 on success, 0 on failure; failure sets *written=0 when non-null and
// leaves the complete output buffer unchanged. No plaintext is released before
// both header and payload authentication. A non-null output is always required.
int kyrin_age_seal(void *, const uint8_t *, size_t, uint8_t *, size_t, size_t *);
int kyrin_age_open(void *, const uint8_t *, size_t, uint8_t *, size_t, size_t *);
#ifdef __cplusplus
}
#endif
#endif
