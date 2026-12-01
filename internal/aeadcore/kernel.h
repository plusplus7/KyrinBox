#ifndef KYRIN_AEAD_KERNEL_H
#define KYRIN_AEAD_KERNEL_H
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
/* Returns 1 on success, 0 on failure. Never retains pointers. Output is written
 * only after success, including authentication for open. All lengths are bytes. */
int kyrin_aes256gcm(int encrypt,const uint8_t* key,size_t key_len,
 const uint8_t* nonce,size_t nonce_len,const uint8_t* aad,size_t aad_len,
 const uint8_t* input,size_t input_len,uint8_t* output,size_t output_capacity,
 size_t* written);
#ifdef __cplusplus
}
#endif
#endif
