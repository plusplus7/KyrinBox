import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
const root = path.resolve("..");
const toolchain = JSON.parse(fs.readFileSync(new URL("./wasm/toolchain.json", import.meta.url)));
// Deployment can supply artifacts from its pinned Emscripten build stage.
if (process.env.KYRIN_CORE_PREBUILT !== "1") {
  const docker = process.env.DOCKER || "docker";
  const downloads = path.resolve(process.env.KYRIN_WASM_DOWNLOADS || "../build/wasm-cache");
  fs.mkdirSync(downloads, { recursive: true });
  // The host build also writes to this directory after the container exits.
  fs.mkdirSync(path.join(root, "web/dist/assets"), { recursive: true });
  execFileSync(docker, [
    "run", "--rm", "--platform", toolchain.corePlatform,
    "-v", `${root}:/src`, "-v", `${downloads}:/cache`,
    toolchain.coreImage, "sh", "/src/web/scripts/wasm/build.sh",
  ], { stdio: "inherit" });
}
for (const name of ["kyrin-core.js", "kyrin-core.wasm", "openssl-LICENSE.txt", "libssh-LICENSE.txt", "libsodium-LICENSE.txt"]) {
  if (!fs.existsSync(path.join(root, "web/dist/assets", name))) throw new Error(`Missing C++ WASM artifact: ${name}`);
}
