// A dedicated worker owns the WASM instance and all imported key references.
// Terminating it on lock also discards Go runtime state.
(globalThis as any).importScripts("/assets/wasm_exec.js");
const scope = globalThis as any;
const ready = (async () => {
  scope.importScripts("/assets/kyrin-core.js");
  const core = await scope.createKyrinCore({
    locateFile: (name: string) => "/assets/" + name,
  });
  scope.kyrinAEAD = core.kyrinAEAD;
  scope.kyrinSSH = core.kyrinSSH;
  // Fail closed before any key import if the compiled core is unavailable.
  const probe = scope.kyrinAEAD(
    true,
    new Uint8Array(32),
    new Uint8Array(12),
    new Uint8Array(),
    new Uint8Array(),
  );
  if (
    !probe ||
    Array.from(probe, (n: any) => n.toString(16).padStart(2, "0")).join("") !==
      "530f8afbc74536b9a963b4f1c4cb738b"
  )
    throw new Error("C++ crypto self-test failed");
  // RFC 8032's empty-message Ed25519 vector checks the compiled SSH verifier
  // using only public information before any user key can be imported.
  const hex = (text: string) =>
    Uint8Array.from(text.match(/../g)!, (n) => parseInt(n, 16));
  const pk = hex(
    "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a",
  );
  const wire = Uint8Array.from([
    0,
    0,
    0,
    11,
    ...new TextEncoder().encode("ssh-ed25519"),
    0,
    0,
    0,
    32,
    ...pk,
  ]);
  const publicKey = new TextEncoder().encode(
    "ssh-ed25519 " + btoa(String.fromCharCode(...wire)),
  );
  const empty = new Uint8Array();
  const handle = scope.kyrinSSH("public", 0, publicKey, empty, empty);
  const signature = hex(
    "e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b",
  );
  try {
    if (
      !handle ||
      !scope.kyrinSSH(
        "verify",
        handle,
        new TextEncoder().encode("ssh-ed25519\0"),
        empty,
        signature,
      )
    )
      throw new Error("C++ SSH self-test failed");
  } finally {
    if (handle) scope.kyrinSSH("free", handle, empty, empty, empty);
  }
  const go = new scope.Go();
  const response = await fetch("/assets/kyrin.wasm", {
    cache: "no-store",
    credentials: "omit",
    redirect: "error",
  });
  if (!response.ok) throw new Error("Local crypto could not load");
  const result = await WebAssembly.instantiate(
    await response.arrayBuffer(),
    go.importObject,
  );
  void go.run(result.instance);
  while (!scope.kyrinLocal)
    await new Promise((resolve) => setTimeout(resolve, 0));
})();
scope.onmessage = async (event: MessageEvent) => {
  const { id, input } = event.data;
  try {
    await ready;
    const result = JSON.parse(scope.kyrinLocal(JSON.stringify(input)));
    scope.postMessage({ id, ...result });
  } catch {
    scope.postMessage({
      id,
      error: "Local crypto unavailable. Use the installed CLI.",
    });
  }
};
export {};
