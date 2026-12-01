# Qualify the embedded console assets

The local qualification recipe uses macOS ARM64 for Go, Node and the server
build, and Docker's Linux ARM64 platform for Emscripten. The exact Go, Node and
bundled npm versions, official macOS tool archive SHA-256s, and Linux ARM64
image manifest digest are in [toolchain.json](toolchain.json). Verify the tool
archives against those digests before installing. The upstream OpenSSL,
libssh and libsodium source archives are verified against
[sources.sha256](sources.sha256) on every build. Only downloads can be shared
between builds. Every native library is built in a new container at fixed
paths under `/tmp/kyrin-wasm-build`, with a fixed locale, timezone and
`SOURCE_DATE_EPOCH`.

Put those tool versions on `PATH` or set `GO` to the pinned Go executable.
Run from the repository root at the source commit under review. Both output
paths must be new. Optionally set `KYRIN_WASM_DOWNLOADS` to the absolute path
of a shared native archive cache.

```sh
node web/scripts/wasm/qualify.mjs build/console-a
node web/scripts/wasm/qualify.mjs build/console-b
cmp build/console-a/browser-assets.json build/console-b/browser-assets.json
node web/scripts/wasm/verify-assets.mjs build/console-a/browser-assets.json \
  build/console-a/source/web/dist
```

The launcher exports committed source, clears the export's tracked `web/dist`,
verifies Go modules, installs npm dependencies from the lockfile, and rebuilds
both WASM implementations and the entire browser bundle. It builds the server
afterward, so the server embeds those bytes. Go's `-trimpath -buildvcs=false`
removes path and VCS-state variation from the WASM. The matching `wasm_exec.js`
comes from the same Go toolchain. The external manifest records the source
commit and tree, build recipe, tool and dependency pins, and every file in
`web/dist`. An artifact-only commit can retain a manifest stamped with its
source parent to avoid a commit hashing itself.

Run the server and TLS suite using synthetic local state. With the server
running, verify its embedded HTTP response bodies against the manifest.

```sh
KYRIN_LISTEN=127.0.0.1:19080 KYRIN_ORIGIN=https://127.0.0.1:19080 \
  KYRIN_DATABASE="$PWD/build/console-a/synthetic.sqlite" \
  build/console-a/kyrin-server
```

```sh
node web/scripts/wasm/verify-assets.mjs build/console-a/browser-assets.json http://127.0.0.1:19080
(cd build/console-a/source/web && KYRIN_TEST_PORT=19493 npm test -- --reporter=list)
```

Playwright compiles its synthetic TLS fixture from the same export and embeds
the same assets. While the suite is running, pass
`https://127.0.0.1:19493` to the verifier to compare the fixture responses too.
The verifier allows the fixture's self-signed certificate on loopback.
Record the browser version, test counts, and failures with the manifest.
