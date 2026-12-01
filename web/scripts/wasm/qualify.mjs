import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { assetDigests, sha256 } from "./asset-digests.mjs";

const root = fileURLToPath(new URL("../../..", import.meta.url));
const recipe = "web/scripts/wasm/";
if (process.argv.length !== 3) {
  throw new Error("Usage: node web/scripts/wasm/qualify.mjs <new-output-directory>");
}
const output = path.resolve(process.argv[2]);
const go = process.env.GO || "go";
const env = {
  ...process.env,
  CGO_ENABLED: "0",
  GOENV: "off",
  GOEXPERIMENT: "",
  GOFLAGS: "",
  GOTOOLCHAIN: "local",
  GOWORK: "off",
  LC_ALL: "C",
  TZ: "UTC",
  npm_config_userconfig: path.join(output, "npm-user.conf"),
  npm_config_globalconfig: path.join(output, "npm-global.conf"),
};
for (const key of ["GOOS", "GOARCH", "GOARM64", "GOROOT", "KYRIN_CORE_PREBUILT", "ESBUILD_BINARY_PATH"]) {
  delete env[key];
}
const text = (command, args, cwd = root) =>
  execFileSync(command, args, { cwd, env, encoding: "utf8" }).trim();
const run = (command, args, cwd = root) =>
  execFileSync(command, args, { cwd, env, stdio: "inherit" });
const git = (...args) => text("git", args);
const commit = git("rev-parse", "HEAD");
const tree = git("rev-parse", "HEAD^{tree}");

// Bootstrap from the selected commit. Local edits cannot change the launcher,
// hash routine, or the build inputs selected for a qualification.
for (const filename of ["qualify.mjs", "asset-digests.mjs"]) {
  const name = recipe + filename;
  const committed = execFileSync("git", ["show", `${commit}:${name}`], { cwd: root, env });
  if (!committed.equals(readFileSync(path.join(root, name)))) {
    throw new Error(`Qualification requires the committed ${name}`);
  }
}
const tracked = (name) => execFileSync("git", ["show", `${commit}:${recipe}${name}`], { cwd: root, env });
const { linuxArm64, ...darwin } = JSON.parse(tracked("toolchain.json"));
const host = `${process.platform}/${process.arch}`;
if (host !== darwin.hostPlatform && host !== linuxArm64.hostPlatform) {
  throw new Error(`Unsupported qualification host: ${host}`);
}
const toolchain = host === linuxArm64.hostPlatform ? { ...darwin, ...linuxArm64 } : darwin;
if (process.version !== toolchain.node || text("node", ["--version"]) !== toolchain.node ||
    text("npm", ["--version"]) !== toolchain.npm ||
    text(go, ["version"]) !== `go version ${toolchain.go} ${host}`) {
  throw new Error(`Required Go, Node and npm: ${toolchain.go}, ${toolchain.node}, ${toolchain.npm}`);
}
const source = path.join(output, "source");
const archive = path.join(output, "source.tar");
mkdirSync(output);
mkdirSync(source);
run("git", ["archive", "--format=tar", "--output", archive, commit]);
run("tar", ["-xf", archive, "-C", source]);
rmSync(archive);
env.GOCACHE = path.join(output, "go-cache");
const web = path.join(source, "web");
const dist = path.join(web, "dist");
rmSync(dist, { recursive: true, force: true });
if (env.KYRIN_WASM_DOWNLOADS) env.KYRIN_WASM_DOWNLOADS = path.resolve(env.KYRIN_WASM_DOWNLOADS);

process.umask(0o022);
run(go, ["mod", "verify"], source);
run("npm", ["ci", "--ignore-scripts", "--no-audit", "--no-fund"], web);
run("npm", ["run", "build"], web);
run(go, ["build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o",
  path.join(output, "kyrin-server"), "./cmd/kyrin-server"], source);

const inputs = {};
for (const name of ["go.mod", "go.sum", "web/package-lock.json"]) {
  inputs[name] = sha256(readFileSync(path.join(source, name)));
}
const manifest = {
  schema: 1,
  source: { commit, tree },
  recipe: recipe + "qualify.mjs",
  toolchain,
  goBuildVCS: false,
  inputs,
  nativeSources: Object.fromEntries(tracked("sources.sha256").toString().trim().split("\n")
    .map((line) => line.split("  ").reverse())),
  assets: assetDigests(dist),
};
writeFileSync(path.join(output, "browser-assets.json"), JSON.stringify(manifest, null, 2) + "\n");
