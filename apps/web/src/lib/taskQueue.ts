import { SerialQueue, waitForResult } from "dougong/advanced";
import { ASYNC_OWNERSHIP_RETIRED, settleBeforeAbort } from "@/lib/asyncOwnership";

// Remote work can outlive its view. Each identity has one queue until its last caller leaves.
export class RetirableTaskCohort {
  readonly #lifetime = new AbortController();
  readonly #queues = new Map<string, { readonly queue: SerialQueue }>();

  constructor(private readonly retiredError: Error) {}

  get retired(): boolean {
    return this.#lifetime.signal.aborted;
  }

  assertCurrent(): void {
    this.#lifetime.signal.throwIfAborted();
  }

  // Already-started work still needs an observer if it retired the view before handoff.
  async settle<T>(operation: Promise<T>): Promise<T> {
    const result = await settleBeforeAbort(operation, this.#lifetime.signal);
    if (result === ASYNC_OWNERSHIP_RETIRED) throw this.retiredError;
    this.assertCurrent();
    return result;
  }

  async run<T>(operation: (signal: AbortSignal) => PromiseLike<T>): Promise<T> {
    const value = await waitForResult(this.#lifetime.signal, operation);
    this.assertCurrent();
    return value;
  }

  async runSerial<T>(identity: string, operation: () => PromiseLike<T>): Promise<T> {
    this.assertCurrent();
    const queue = this.#queues.get(identity)?.queue ?? new SerialQueue();
    const registration = { queue };
    this.#queues.set(identity, registration);
    try {
      return await this.run((signal) => queue.run(operation, signal));
    } finally {
      if (this.#queues.get(identity) === registration) this.#queues.delete(identity);
    }
  }

  hasSerialWork(identity: string): boolean {
    return this.#queues.has(identity);
  }

  retire(): void {
    this.#lifetime.abort(this.retiredError);
    this.#queues.clear();
  }
}
