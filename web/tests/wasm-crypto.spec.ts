import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

// Run the shared Go contracts against the actual C++ module in Chrome. The
// Node/aeadcompat suite is separate and cannot establish this backend's parity.
for (const pkg of ["sshcore", "cryptobox"]) {
  test(`C++ browser backend passes shared ${pkg} interoperability contracts`, async ({
    page,
    context,
  }) => {
    test.setTimeout(120000);
    const file = path.resolve(`../build/wasm-tests/${pkg}.wasm`);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    execFileSync(
      process.env.GO || "go",
      ["test", "-c", "-o", file, `./internal/${pkg}`],
      {
        cwd: "..",
        env: { ...process.env, GOOS: "js", GOARCH: "wasm", CGO_ENABLED: "0" },
      },
    );
    await context.route("**/test/crypto-contract.wasm", (route) =>
      route.fulfill({
        contentType: "application/wasm",
        body: fs.readFileSync(file),
      }),
    );
    await context.route("**/test/crypto-contract.js", (route) =>
      route.fulfill({
        contentType: "application/javascript",
        body: `
      importScripts('/assets/wasm_exec.js', '/assets/kyrin-core.js');
      const lines = [];
      const originalLog = console.log;
      console.log = (...parts) => { lines.push(parts.join(' ')); originalLog(...parts); };
      (async () => { try {
        const core = await createKyrinCore({ locateFile: n => '/assets/' + n });
        globalThis.kyrinAEAD = core.kyrinAEAD;
        globalThis.kyrinSSH = core.kyrinSSH;
        const go = new Go();
        go.argv = ['crypto-contract', '-test.v'];
        go.exit = code => postMessage({exitCode:code,output:lines.join('\\n')});
        const module = await WebAssembly.instantiate(await (await fetch('/test/crypto-contract.wasm')).arrayBuffer(),go.importObject);
        await go.run(module.instance);
      } catch(e) { postMessage({error:String(e),output:lines.join('\\n')}); } })();
    `,
      }),
    );
    await page.goto("/");
    const result = await page.evaluate(
      () =>
        new Promise<any>((resolve) => {
          const worker = new Worker("/test/crypto-contract.js");
          worker.onmessage = (event) => {
            worker.terminate();
            resolve(event.data);
          };
          worker.onerror = (event) => {
            worker.terminate();
            resolve({ error: event.message });
          };
        }),
    );
    expect(result.error, result.output).toBeUndefined();
    expect(result.exitCode, result.output).toBe(0);
    expect(result.output).toContain("PASS");
  });
}
