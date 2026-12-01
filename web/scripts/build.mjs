import "./build-core.mjs";
import { build } from "esbuild";
import fs from "node:fs";
import { execFileSync } from "node:child_process";
import path from "node:path";
const go = process.env.GO || "go";
const goEnv = {
  ...process.env,
  GOENV: "off",
  GOFLAGS: "",
  GOWORK: "off",
  GOWASM: "",
  GOEXPERIMENT: "",
  GOTOOLCHAIN: "local",
  GOOS: "js",
  GOARCH: "wasm",
  CGO_ENABLED: "0",
};
fs.mkdirSync("dist/assets", { recursive: true });
execFileSync(
  go,
  [
    "build",
    "-mod=readonly",
    "-trimpath",
    "-buildvcs=false",
    "-o",
    path.resolve("dist/assets/kyrin.wasm"),
    "./cmd/kyrin-wasm",
  ],
  {
    cwd: "..",
    env: goEnv,
    stdio: "inherit",
  },
);
const goroot = execFileSync(go, ["env", "GOROOT"], { encoding: "utf8", env: goEnv }).trim();
fs.copyFileSync(
  path.join(goroot, "lib/wasm/wasm_exec.js"),
  "dist/assets/wasm_exec.js",
);
await build({
  entryPoints: ["src/main.ts", "src/worker.ts"],
  bundle: true,
  outdir: "dist/assets",
  format: "iife",
  target: "es2022",
  minify: true,
});
fs.copyFileSync("src/index.html", "dist/index.html");
fs.copyFileSync("src/style.css", "dist/assets/style.css");
fs.cpSync("src/fonts", "dist/assets/fonts", { recursive: true });
