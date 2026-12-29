import { waitForResult } from "dougong";

/**
 * Remote work can outlive its view. The work of one identity runs in order until its last caller leaves.
 */
export class RetirableTaskCohort {
  readonly #lifetime = new AbortController();
  readonly #latest = new Map<string, Promise<unknown>>();

  constructor(private readonly retiredError: Error) {}

  get retired(): boolean {
    return this.#lifetime.signal.aborted;
  }

  assertCurrent(): void {
    this.#lifetime.signal.throwIfAborted();
  }

  async run<T>(operation: (signal: AbortSignal) => T): Promise<Awaited<T>> {
    const value = await waitForResult(this.#lifetime.signal, operation);
    this.assertCurrent();
    return value;
  }

  async runSerial<T>(identity: string, operation: () => PromiseLike<T>): Promise<T> {
    this.assertCurrent();
    const work = Promise.allSettled([this.#latest.get(identity)]).then(() => {
      this.assertCurrent();
      return operation();
    });
    this.#latest.set(identity, work);
    try {
      return await this.run(() => work);
    } finally {
      if (this.#latest.get(identity) === work) this.#latest.delete(identity);
    }
  }

  hasSerialWork(identity: string): boolean {
    return this.#latest.has(identity);
  }

  retire(): void {
    this.#lifetime.abort(this.retiredError);
    this.#latest.clear();
  }
}
