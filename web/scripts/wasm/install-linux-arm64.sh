#!/usr/bin/env bash
# Install exactly the qualification recipe's Linux ARM64 tool archives.
set -euo pipefail

dest=${1:?Usage: install-linux-arm64.sh NEW_TOOL_DIRECTORY}
test "$(uname -s)/$(uname -m)" = Linux/aarch64
pins="$(dirname "${BASH_SOURCE[0]}")/toolchain.json"
go_version=$(jq -er .go "$pins")
node_version=$(jq -er .node "$pins")
go_sha=$(jq -er .linuxArm64.goArchiveSHA256 "$pins")
node_sha=$(jq -er .linuxArm64.nodeArchiveSHA256 "$pins")
go_archive="$go_version.linux-arm64.tar.gz"
node_archive="node-$node_version-linux-arm64.tar.xz"

mkdir "$dest"
cd "$dest"
curl --fail --silent --show-error --location --retry 3 --output "$go_archive" "https://go.dev/dl/$go_archive"
curl --fail --silent --show-error --location --retry 3 --output "$node_archive" "https://nodejs.org/dist/$node_version/$node_archive"
printf '%s  %s\n' "$go_sha" "$go_archive" "$node_sha" "$node_archive" | sha256sum --check >&2
tar -xf "$go_archive"
tar -xf "$node_archive"
rm "$go_archive" "$node_archive"
printf '%s\n' "$PWD/go/bin" "$PWD/node-$node_version-linux-arm64/bin"
