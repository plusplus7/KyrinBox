// Standalone bounded-age C ABI checks, with generated test-only key material.
#include "agefile.h"
#include "kernel.h"
#include <algorithm>
#include <array>
#include <cassert>
#include <iostream>
#include <openssl/evp.h>
#include <openssl/pem.h>
#include <vector>
using Bytes = std::vector<uint8_t>;
struct Key {
  void *p;
  explicit Key(uint8_t seedByte) {
    std::array<uint8_t,32> seed{}; seed.fill(seedByte);
    auto key = EVP_PKEY_new_raw_private_key(EVP_PKEY_ED25519,nullptr,seed.data(),seed.size());
    auto bio = BIO_new(BIO_s_mem());
    assert(key && bio && PEM_write_bio_PrivateKey(bio,key,nullptr,nullptr,0,nullptr,nullptr));
    char *raw=nullptr; auto n=BIO_get_mem_data(bio,&raw);
    p=kyrin_ssh_private(reinterpret_cast<const uint8_t *>(raw),size_t(n),nullptr,0);
    BIO_free(bio); EVP_PKEY_free(key); assert(p);
  }
  ~Key(){kyrin_ssh_free(p);}
};
int main(){
  Key key(7),wrong(8);
  Bytes out(65536,0xa5);size_t written=77;
  auto unchanged=[&]{assert(written==0);assert(std::all_of(out.begin(),out.end(),[](uint8_t b){return b==0xa5;}));written=77;};
  const uint8_t p[]={1,2,3};
  assert(!kyrin_age_seal(nullptr,p,3,out.data(),out.size(),&written));unchanged();
  assert(!kyrin_age_seal(key.p,nullptr,1,out.data(),out.size(),&written));unchanged();
  assert(!kyrin_age_seal(key.p,p,4097,out.data(),out.size(),&written));unchanged();
  assert(!kyrin_age_seal(key.p,p,3,out.data(),1,&written));unchanged();
  assert(!kyrin_age_seal(key.p,p,3,nullptr,out.size(),&written));unchanged();
  assert(!kyrin_age_seal(key.p,p,3,out.data(),out.size(),nullptr));
  Bytes sealed(65536);size_t size=0;
  assert(kyrin_age_seal(key.p,p,3,sealed.data(),sealed.size(),&size));sealed.resize(size);
  assert(!kyrin_age_open(nullptr,sealed.data(),sealed.size(),out.data(),out.size(),&written));unchanged();
  assert(!kyrin_age_open(key.p,nullptr,1,out.data(),out.size(),&written));unchanged();
  assert(!kyrin_age_open(key.p,sealed.data(),65537,out.data(),out.size(),&written));unchanged();
  assert(!kyrin_age_open(key.p,sealed.data(),sealed.size(),nullptr,out.size(),&written));unchanged();
  assert(!kyrin_age_open(key.p,sealed.data(),sealed.size(),out.data(),2,&written));unchanged();
  assert(!kyrin_age_open(wrong.p,sealed.data(),sealed.size(),out.data(),out.size(),&written));unchanged();
  assert(!kyrin_age_open(key.p,sealed.data(),sealed.size(),out.data(),out.size(),nullptr));
  for(size_t i=0;i<sealed.size();++i){
    auto corrupt=sealed;corrupt[i]^=1;
    assert(!kyrin_age_open(key.p,corrupt.data(),corrupt.size(),out.data(),out.size(),&written));unchanged();
    assert(!kyrin_age_open(key.p,sealed.data(),i,out.data(),out.size(),&written));unchanged();
  }
  auto trailing=sealed;trailing.push_back(0);
  assert(!kyrin_age_open(key.p,trailing.data(),trailing.size(),out.data(),out.size(),&written));unchanged();
  assert(kyrin_age_open(key.p,sealed.data(),sealed.size(),out.data(),out.size(),&written));
  assert(written==3 && std::equal(p,p+3,out.begin()));
  assert(std::all_of(out.begin()+3,out.end(),[](uint8_t b){return b==0xa5;}));
  for(size_t n: {size_t(0),size_t(4096)}){
    Bytes plain(n,0x6a);sealed.resize(65536);
    assert(kyrin_age_seal(key.p,plain.data(),plain.size(),sealed.data(),sealed.size(),&size));sealed.resize(size);
    out.assign(out.size(),0xa5);
    assert(kyrin_age_open(key.p,sealed.data(),sealed.size(),out.data(),n,&written));
    assert(written==n && std::equal(plain.begin(),plain.end(),out.begin()));
    assert(std::all_of(out.begin()+n,out.end(),[](uint8_t b){return b==0xa5;}));
  }
  std::cout<<"age native ABI checks passed\n";
}
