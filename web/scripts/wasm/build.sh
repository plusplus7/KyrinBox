#!/bin/sh
set -eu
# Run in a fresh Emscripten container. Only verified archives may be cached.
root=${1:-/src}
downloads=${2:-/cache}
work=/tmp/kyrin-wasm-build
mkdir "$work"
trap 'rm -rf "$work"' EXIT
export LC_ALL=C TZ=UTC SOURCE_DATE_EPOCH=0
umask 022
mkdir -p "$downloads" "$root/web/dist/assets"
. "$root/web/scripts/wasm/fetch-source.sh"

version=3.5.9
archive="$downloads/openssl-$version.tar.gz"
fetch_source "$archive" "https://github.com/openssl/openssl/releases/download/openssl-$version/openssl-$version.tar.gz"
tar xzf "$archive" -C "$work"
prefix="$work/openssl"
cd "$work/openssl-$version"
emconfigure ./Configure linux-generic32 --cross-compile-prefix= no-engine no-afalgeng no-asm no-shared no-threads no-tests no-apps no-module no-dso no-ui-console no-sock no-posix-io --prefix="$prefix" --libdir=lib
emmake make -j4 build_libs
emmake make install_dev
cp LICENSE.txt "$root/web/dist/assets/openssl-LICENSE.txt"

sh "$root/web/scripts/wasm/build-ssh-deps.sh" "$root" "$downloads" "$work" "$prefix"
cp "$work/libssh-0.12.2/COPYING" "$root/web/dist/assets/libssh-LICENSE.txt"
cp "$work/libsodium-1.0.22/LICENSE" "$root/web/dist/assets/libsodium-LICENSE.txt"
cd "$root"
em++ "$root/internal/aeadcore/kernel.cc" "$root/internal/sshcore/kernel.cc" "$root/internal/sshcore/agefile.cc" \
  "$work/libssh/lib/libssh.a" "$work/sodium/lib/libsodium.a" "$prefix/lib/libcrypto.a" \
  -I"$prefix/include" -I"$work/libssh/include" -I"$work/sodium/include" -std=c++17 -O2 -fexceptions --no-entry \
  -sMODULARIZE=1 -sEXPORT_NAME=createKyrinCore -sENVIRONMENT=worker \
  -sALLOW_MEMORY_GROWTH=1 -sMAXIMUM_MEMORY=67108864 -sFILESYSTEM=0 \
  '-sEXPORTED_FUNCTIONS=["_kyrin_aes256gcm","_kyrin_ssh_private","_kyrin_ssh_public","_kyrin_ssh_free","_kyrin_ssh_wire","_kyrin_ssh_sign","_kyrin_ssh_verify","_kyrin_ssh_wrap","_kyrin_ssh_unwrap","_kyrin_age_seal","_kyrin_age_open","_malloc","_free"]' \
  '-sEXPORTED_RUNTIME_METHODS=["HEAPU8","HEAPU32"]' \
  --post-js "$root/web/scripts/wasm/post.js" \
  -o "$root/web/dist/assets/kyrin-core.js"
