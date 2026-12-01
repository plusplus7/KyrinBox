#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
read -r -a crypto_flags <<< "$(pkg-config --cflags --libs libcrypto libssh libsodium)"
"${CXX:-c++}" -std=c++17 -Wall -Wextra -Werror -fsanitize=address,undefined -fno-omit-frame-pointer -Iinternal/sshcore internal/sshcore/kernel.cc internal/sshcore/testdata/kernel_test.cc "${crypto_flags[@]}" -o build/cpp-ssh-kernel-test
ASAN_OPTIONS=detect_leaks=0 build/cpp-ssh-kernel-test
"${CXX:-c++}" -std=c++17 -Wall -Wextra -Werror -fsanitize=address,undefined -fno-omit-frame-pointer -Iinternal/sshcore internal/sshcore/kernel.cc internal/sshcore/agefile.cc internal/sshcore/testdata/agefile_abi_test.cc "${crypto_flags[@]}" -o build/cpp-agefile-test
ASAN_OPTIONS=detect_leaks=0 build/cpp-agefile-test
