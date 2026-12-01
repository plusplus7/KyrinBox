// Runs only in the dedicated crypto worker. No key or plaintext is retained.
Module['kyrinAEAD'] = function(encrypt, key, nonce, input, aad) {
  if (key.length !== 32 || nonce.length !== 12 || aad.length > 4096 ||
      input.length > (encrypt ? 1048576 : 1048592) || (!encrypt && input.length < 16)) return null;
  const allocations = [];
  function alloc(size) {
    const ptr = Module['_malloc'](Math.max(1, size));
    if (!ptr) throw new Error('crypto allocation failed');
    allocations.push([ptr, Math.max(1, size)]);
    return ptr;
  }
  function copy(bytes) { const p = alloc(bytes.length); Module['HEAPU8'].set(bytes, p); return p; }
  try {
    const k = copy(key), n = copy(nonce), a = copy(aad), i = copy(input);
    const size = encrypt ? input.length + 16 : input.length - 16;
    const o = alloc(size), written = alloc(4);
    const ok = Module['_kyrin_aes256gcm'](encrypt ? 1 : 0, k, key.length, n, nonce.length,
      a, aad.length, i, input.length, o, size, written);
    if (ok !== 1 || Module['HEAPU32'][written >>> 2] !== size) return null;
    return Module['HEAPU8'].slice(o, o + size);
  } finally {
    for (const [ptr, size] of allocations) {
      Module['HEAPU8'].fill(0, ptr, ptr + size);
      Module['_free'](ptr);
    }
  }
};

// Key handles stay inside the crypto worker; temporary crossing buffers are
// wiped after every call. All cryptographic operations execute in the C++ ABI.
Module['kyrinSSH'] = function(op, handle, a, b, c) {
  const allocations = [];
  function alloc(size) {
    const length = Math.max(1, size), ptr = Module['_malloc'](length);
    if (!ptr) throw new Error('crypto allocation failed');
    allocations.push([ptr, length]);
    Module['HEAPU8'].fill(0, ptr, ptr + length);
    return ptr;
  }
  function copy(bytes) { const p = alloc(bytes.length); Module['HEAPU8'].set(bytes, p); return p; }
  function finish(ptr, written, capacity) {
    const n = Module['HEAPU32'][written >>> 2];
    if (n > capacity) throw new Error('invalid crypto output');
    return Module['HEAPU8'].slice(ptr, ptr+n);
  }
  if (a.length > 2097152 || b.length > 2097152 || c.length > 16384) return null;
  try {
    if (op === 'free') { Module['_kyrin_ssh_free'](handle); return true; }
    const pa = copy(a), pb = copy(b), pc = copy(c);
    if (op === 'private') {
      if (a.length > 1048576 || b.length > 1048576) return 0;
      return Module['_kyrin_ssh_private'](pa, a.length, pb, b.length);
    }
    if (op === 'public') {
      if (a.length > 65536) return 0;
      return Module['_kyrin_ssh_public'](pa, a.length);
    }
    if (op === 'verify') return Module['_kyrin_ssh_verify'](handle, pa, pb, b.length, pc, c.length) === 1;
    const capacity = op === 'seal' ? 65536 : op === 'open' ? 4096 : 16384;
    const out = alloc(capacity), written = alloc(4);
    let ok;
    if (op === 'wire') ok = Module['_kyrin_ssh_wire'](handle, out, capacity, written);
    else if (op === 'sign') ok = Module['_kyrin_ssh_sign'](handle, pa, pb, b.length, out, capacity, written);
    else if (op === 'unwrap') ok = Module['_kyrin_ssh_unwrap'](handle, pa, a.length, pb, b.length, out, capacity, written);
    else if (op === 'seal') ok = Module['_kyrin_age_seal'](handle, pa, a.length, out, capacity, written);
    else if (op === 'open') ok = Module['_kyrin_age_open'](handle, pa, a.length, out, capacity, written);
    else if (op === 'wrap') {
      const ep = alloc(32);
      ok = Module['_kyrin_ssh_wrap'](handle, pa, a.length, out, capacity, written, ep, 32);
      if (ok !== 1) return null;
      return { body: finish(out, written, capacity), ep: Module['HEAPU8'].slice(ep, ep+32) };
    } else return null;
    return ok === 1 ? finish(out, written, capacity) : null;
  } finally {
    for (const [ptr, length] of allocations) {
      Module['HEAPU8'].fill(0, ptr, ptr + length);
      Module['_free'](ptr);
    }
  }
};
