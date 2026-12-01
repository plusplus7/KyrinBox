#!/bin/sh
set -eu
root=$1
downloads=$2
work=$3
openssl=$4
. "$root/web/scripts/wasm/fetch-source.sh"
cd "$work"

archive="$downloads/libsodium-1.0.22.tar.gz"
fetch_source "$archive" https://download.libsodium.org/libsodium/releases/libsodium-1.0.22.tar.gz
tar xzf "$archive"
cd libsodium-1.0.22
emconfigure ./configure --host=wasm32-unknown-emscripten --disable-shared --disable-asm --disable-ssp --without-pthreads --prefix="$work/sodium"
emmake make -j4
emmake make install

cd "$work"
archive="$downloads/libssh-0.12.2.tar.xz"
fetch_source "$archive" https://www.libssh.org/files/0.12/libssh-0.12.2.tar.xz
tar xf "$archive"
emcmake cmake -S libssh-0.12.2 -B libssh-build -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$work/libssh" -DOPENSSL_ROOT_DIR="$openssl" -DOPENSSL_INCLUDE_DIR="$openssl/include" -DOPENSSL_CRYPTO_LIBRARY="$openssl/lib/libcrypto.a" -DOPENSSL_USE_STATIC_LIBS=ON -DBUILD_SHARED_LIBS=OFF -DWITH_ZLIB=OFF -DWITH_GSSAPI=OFF -DWITH_EXAMPLES=OFF -DWITH_SERVER=OFF -DWITH_SFTP=OFF -DWITH_PCAP=OFF -DWITH_NACL=OFF -DUNIT_TESTING=OFF
emmake cmake --build libssh-build -j4
emmake cmake --install libssh-build
