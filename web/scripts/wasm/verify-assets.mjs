import { readFileSync } from "node:fs";
import http from "node:http";
import https from "node:https";
import { assetDigests, sha256 } from "./asset-digests.mjs";

const [file, target] = process.argv.slice(2);
if (process.argv.length !== 4) {
  throw new Error("Usage: node web/scripts/wasm/verify-assets.mjs <manifest> <dist-directory|loopback-origin>");
}
const manifest = JSON.parse(readFileSync(file));
if (manifest.schema !== 1) throw new Error("Unsupported asset manifest schema");
const expected = Object.entries(manifest.assets);
if (expected.length === 0) throw new Error("Empty asset manifest");

function fetchAsset(url) {
  const client = url.protocol === "https:" ? https : http;
  return new Promise((resolve, reject) => {
    const request = client.get(url, { rejectUnauthorized: false, timeout: 10000 }, (response) => {
      if (response.statusCode !== 200) {
        response.resume();
        reject(new Error(`${url.pathname}: HTTP ${response.statusCode}`));
        return;
      }
      const chunks = [];
      response.on("error", reject);
      response.on("data", (chunk) => chunks.push(chunk));
      response.on("end", () => resolve(Buffer.concat(chunks)));
    });
    request.on("error", reject);
    request.on("timeout", () => request.destroy(new Error(`${url.pathname}: request timed out`)));
  });
}

let actual;
if (/^https?:\/\//.test(target)) {
  const origin = new URL(target);
  if (origin.hostname !== "127.0.0.1" || target.replace(/\/$/, "") !== origin.origin) {
    throw new Error("Expected a loopback HTTP(S) origin");
  }
  actual = {};
  for (const [name] of expected) {
    if (name !== "index.html" && !name.startsWith("assets/")) {
      throw new Error(`Unexpected served asset path: ${name}`);
    }
    const pathname = name === "index.html" ? "/" : "/" + name.split("/").map(encodeURIComponent).join("/");
    actual[name] = sha256(await fetchAsset(new URL(pathname, origin)));
  }
} else {
  actual = assetDigests(target);
}
for (const [name, digest] of expected) {
  if (digest !== actual[name]) throw new Error(`SHA-256 mismatch: ${name}`);
}
if (Object.keys(actual).length !== expected.length) throw new Error("Unexpected files in asset directory");
console.log(`Verified ${expected.length} assets for ${manifest.source.commit}`);
