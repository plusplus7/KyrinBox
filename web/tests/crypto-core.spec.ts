import { test, expect } from "@playwright/test";

// Backend evidence complements the existing native/browser signature, encrypted
// key, history-grant and envelope fixtures; a Go-only browser must fail this.
test("worker uses the C++ SSH and complete age envelope backends", async ({
  page,
}) => {
  await page.goto("/");
  const result = await page.evaluate(
    () =>
      new Promise<any>((resolve) => {
        const worker = new Worker("/assets/worker.js");
        worker.onmessage = (event) => {
          worker.terminate();
          resolve(event.data);
        };
        worker.postMessage({ id: 1, input: { op: "backends" } });
      }),
  );
  expect(result.error).toBeUndefined();
  expect(result.value).toEqual({
    body: "cpp-openssl-wasm",
    ssh: "cpp-openssl-libssh-libsodium-wasm",
    envelope: "cpp-openssl-age-wasm",
  });
});
