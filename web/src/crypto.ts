export class LocalCrypto {
  private worker?: Worker;
  private id = 0;
  private pending = new Map<
    number,
    { resolve: (v: any) => void; reject: (e: Error) => void }
  >();
  call(input: Record<string, unknown>): Promise<any> {
    if (!this.worker) {
      this.worker = new Worker("/assets/worker.js");
      this.worker.onmessage = (event) => {
        const { id, value, error } = event.data;
        const p = this.pending.get(id);
        if (!p) return;
        this.pending.delete(id);
        error ? p.reject(new Error(error)) : p.resolve(value);
      };
      this.worker.onerror = () => this.lock();
    }
    const id = ++this.id;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.worker!.postMessage({ id, input });
    });
  }
  lock() {
    this.worker?.terminate();
    this.worker = undefined;
    for (const p of this.pending.values()) p.reject(new Error("Locked"));
    this.pending.clear();
  }
}
