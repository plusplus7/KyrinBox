#include "kernel.h"
#include <algorithm>
#include <array>
#include <cassert>
#include <cstdio>
#include <functional>
#include <vector>
static void rejected(const std::function<int(uint8_t*,size_t*)>& call){std::array<uint8_t,128> out;out.fill(0xbb);size_t written=999;assert(call(out.data(),&written)==0);assert(written==0);assert(std::all_of(out.begin(),out.end(),[](uint8_t x){return x==0xbb;}));}
int main(){
 std::array<uint8_t,32> key{};std::array<uint8_t,12> iv{};std::array<uint8_t,16> plain{};std::array<uint8_t,32> sealed{};size_t written=0;
 assert(kyrin_aes256gcm(1,key.data(),32,iv.data(),12,nullptr,0,plain.data(),16,sealed.data(),32,&written)==1&&written==32);
 rejected([&](auto out,auto used){return kyrin_aes256gcm(2,key.data(),32,iv.data(),12,nullptr,0,plain.data(),16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,nullptr,32,iv.data(),12,nullptr,0,plain.data(),16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),16,iv.data(),12,nullptr,0,plain.data(),16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),32,nullptr,12,nullptr,0,plain.data(),16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),32,iv.data(),11,nullptr,0,plain.data(),16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),32,iv.data(),12,nullptr,1,plain.data(),16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),32,iv.data(),12,nullptr,0,nullptr,16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),32,iv.data(),12,nullptr,0,plain.data(),16,out,31,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),32,iv.data(),12,nullptr,0,plain.data(),(1U<<20)+1,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(1,key.data(),32,iv.data(),12,plain.data(),4097,plain.data(),16,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(0,key.data(),32,iv.data(),12,nullptr,0,sealed.data(),15,out,128,used);});
 rejected([&](auto out,auto used){return kyrin_aes256gcm(0,key.data(),32,iv.data(),12,nullptr,0,sealed.data(),32,out,15,used);});
 rejected([&](auto,auto used){return kyrin_aes256gcm(1,key.data(),32,iv.data(),12,nullptr,0,plain.data(),16,nullptr,32,used);});
 assert(kyrin_aes256gcm(1,key.data(),32,iv.data(),12,nullptr,0,plain.data(),16,sealed.data(),32,nullptr)==0);
 std::vector<uint8_t> aad(4096,0x11);assert(kyrin_aes256gcm(1,key.data(),32,iv.data(),12,aad.data(),aad.size(),plain.data(),16,sealed.data(),32,&written)==1);
 for(int which=0;which<3;which++){auto cipher=sealed;auto nonce=iv;auto changed_aad=aad;if(which==0)cipher[0]^=1;if(which==1)nonce[0]^=1;if(which==2)changed_aad[0]^=1;rejected([&](auto out,auto used){return kyrin_aes256gcm(0,key.data(),32,nonce.data(),12,changed_aad.data(),changed_aad.size(),cipher.data(),32,out,128,used);});}
 std::puts("C++ ABI rejection/authentication tests passed");
}
