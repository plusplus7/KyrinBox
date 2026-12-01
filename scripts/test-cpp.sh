#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
read -r -a crypto_flags <<< "$(pkg-config --cflags --libs libcrypto)"
"${CXX:-c++}" -std=c++17 -Wall -Wextra -Werror -fsanitize=address,undefined -fno-omit-frame-pointer -Iinternal/aeadcore internal/aeadcore/kernel.cc internal/aeadcore/testdata/kernel_test.cc "${crypto_flags[@]}" -o build/cpp-kernel-test
ASAN_OPTIONS=detect_leaks=0 build/cpp-kernel-test
