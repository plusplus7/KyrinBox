//go:build cgo && !js

#include "kernel.h"
#include <openssl/crypto.h>
#include <openssl/evp.h>
#include <cstring>
#include <memory>
#include <vector>

namespace {
constexpr size_t max_text = 1U << 20;
struct SecretBuffer {
 std::vector<uint8_t> bytes;
 explicit SecretBuffer(size_t size): bytes(size) {}
 ~SecretBuffer(){if(!bytes.empty()) OPENSSL_cleanse(bytes.data(),bytes.size());}
};
}
extern "C" int kyrin_aes256gcm(int encrypt,const uint8_t* key,size_t key_len,
 const uint8_t* nonce,size_t nonce_len,const uint8_t* aad,size_t aad_len,
 const uint8_t* input,size_t input_len,uint8_t* output,size_t capacity,size_t* written) {
 if(!written) return 0;
 *written=0;
 if((encrypt!=0&&encrypt!=1)||!key||key_len!=32||!nonce||nonce_len!=12||aad_len>4096||(aad_len&&!aad)||(input_len&&!input)) return 0;
 if((encrypt&&input_len>max_text)||(!encrypt&&(input_len<16||input_len>max_text+16))) return 0;
 const size_t text_len=encrypt?input_len:input_len-16;
 const size_t result_len=encrypt?text_len+16:text_len;
 if(capacity<result_len||(result_len&&!output)) return 0;
 try {
  std::unique_ptr<EVP_CIPHER_CTX,decltype(&EVP_CIPHER_CTX_free)> ctx(EVP_CIPHER_CTX_new(),EVP_CIPHER_CTX_free);
  if(!ctx) return 0;
  if(EVP_CipherInit_ex(ctx.get(),EVP_aes_256_gcm(),nullptr,nullptr,nullptr,encrypt)!=1) return 0;
  if(EVP_CIPHER_CTX_ctrl(ctx.get(),EVP_CTRL_GCM_SET_IVLEN,12,nullptr)!=1) return 0;
  if(EVP_CipherInit_ex(ctx.get(),nullptr,nullptr,key,nonce,encrypt)!=1) return 0;
  int used=0;
  if(aad_len&&EVP_CipherUpdate(ctx.get(),nullptr,&used,aad,static_cast<int>(aad_len))!=1) return 0;
  SecretBuffer tmp(text_len+16);
  used=0;
  if(text_len&&EVP_CipherUpdate(ctx.get(),tmp.bytes.data(),&used,input,static_cast<int>(text_len))!=1) return 0;
  if(!encrypt&&EVP_CIPHER_CTX_ctrl(ctx.get(),EVP_CTRL_GCM_SET_TAG,16,const_cast<uint8_t*>(input+text_len))!=1) return 0;
  int final_used=0;
  if(EVP_CipherFinal_ex(ctx.get(),tmp.bytes.data()+used,&final_used)!=1) return 0;
  if(static_cast<size_t>(used+final_used)!=text_len) return 0;
  if(encrypt&&EVP_CIPHER_CTX_ctrl(ctx.get(),EVP_CTRL_GCM_GET_TAG,16,tmp.bytes.data()+text_len)!=1) return 0;
  if(result_len) std::memcpy(output,tmp.bytes.data(),result_len);
  *written=result_len;
  return 1;
 } catch(...) { return 0; }
}
