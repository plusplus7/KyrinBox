import { createHash } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";
import path from "node:path";

export function sha256(bytes) {
  return createHash("sha256").update(bytes).digest("hex");
}

export function assetDigests(directory) {
  const names = [];
  function visit(relative) {
    for (const entry of readdirSync(path.join(directory, relative), { withFileTypes: true })) {
      const name = path.posix.join(relative, entry.name);
      if (entry.isDirectory()) visit(name);
      else if (entry.isFile()) names.push(name);
      else throw new Error(`Unexpected asset type: ${name}`);
    }
  }
  visit("");
  return Object.fromEntries(names.sort().map((name) => [name, sha256(readFileSync(path.join(directory, name)))]));
}
