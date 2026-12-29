export const ASYNC_OWNERSHIP_RETIRED = Symbol("async-ownership.retired");

export class GenerationRetiredError extends Error {
  override readonly name = "GenerationRetiredError";

  constructor(readonly owner: string) {
    super(`${owner}_retired`);
  }
}

export function wasGenerationRetired(error: unknown): boolean {
  return error instanceof GenerationRetiredError;
}

export function settleBeforeAbort<T>(
  operation: Promise<T>,
  signal: AbortSignal,
): Promise<T | typeof ASYNC_OWNERSHIP_RETIRED> {
  return new Promise((resolve, reject) => {
    const onAbort = () => resolve(ASYNC_OWNERSHIP_RETIRED);
    if (signal.aborted) {
      onAbort();
    } else {
      signal.addEventListener("abort", onAbort, { once: true });
    }
    void operation
      .then(resolve, reject)
      .finally(() => signal.removeEventListener("abort", onAbort));
  });
}

/** The timer owns only opening. An admitted stream keeps its parent's signal. */
export async function settleBeforeDeadline<T>(
  lifetime: AbortSignal,
  timeoutMs: number,
  timeoutError: Error,
  start: (signal: AbortSignal) => Promise<T>,
): Promise<T | typeof ASYNC_OWNERSHIP_RETIRED> {
  if (lifetime.aborted) return ASYNC_OWNERSHIP_RETIRED;
  const deadline = new AbortController();
  const signal = AbortSignal.any([lifetime, deadline.signal]);
  const timer = setTimeout(() => deadline.abort(timeoutError), timeoutMs);
  try {
    const result = await settleBeforeAbort(start(signal), signal);
    if (result === ASYNC_OWNERSHIP_RETIRED && signal.reason === timeoutError) throw timeoutError;
    return result;
  } finally {
    clearTimeout(timer);
  }
}
