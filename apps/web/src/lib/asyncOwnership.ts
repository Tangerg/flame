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
  disposeLateValue?: (value: T) => void,
): Promise<T | typeof ASYNC_OWNERSHIP_RETIRED> {
  return new Promise((resolve, reject) => {
    let settled = false;
    const onAbort = () => {
      if (settled) return;
      settled = true;
      signal.removeEventListener("abort", onAbort);
      resolve(ASYNC_OWNERSHIP_RETIRED);
    };
    if (signal.aborted) onAbort();
    else signal.addEventListener("abort", onAbort, { once: true });

    void operation.then(
      (value) => {
        if (settled) {
          disposeLateValue?.(value);
          return;
        }
        settled = true;
        signal.removeEventListener("abort", onAbort);
        resolve(value);
      },
      (error: unknown) => {
        if (settled) return;
        settled = true;
        signal.removeEventListener("abort", onAbort);
        reject(error);
      },
    );
  });
}

// The timer owns only opening. An admitted stream keeps its parent's signal.
export async function settleBeforeDeadline<T>(
  lifetime: AbortSignal,
  timeoutMs: number,
  timeoutError: Error,
  start: (signal: AbortSignal) => Promise<T>,
  disposeLateValue?: (value: T) => void,
): Promise<T | typeof ASYNC_OWNERSHIP_RETIRED> {
  if (lifetime.aborted) return ASYNC_OWNERSHIP_RETIRED;
  const deadline = new AbortController();
  const signal = AbortSignal.any([lifetime, deadline.signal]);
  const timer = setTimeout(() => deadline.abort(timeoutError), timeoutMs);
  try {
    const result = await settleBeforeAbort(start(signal), signal, disposeLateValue);
    if (result === ASYNC_OWNERSHIP_RETIRED && signal.reason === timeoutError) throw timeoutError;
    return result;
  } finally {
    clearTimeout(timer);
  }
}

type NextTaskSettlement<T> =
  { status: "fulfilled"; value: T } | { status: "rejected" } | { status: "pending" };

function settleWithinNextTask<T>(operation: Promise<T>): Promise<NextTaskSettlement<T>> {
  return new Promise((resolve) => {
    let settled = false;
    const finish = (result: NextTaskSettlement<T>) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      resolve(result);
    };
    const timer = setTimeout(() => finish({ status: "pending" }), 0);
    void operation.then(
      (value) => finish({ status: "fulfilled", value }),
      () => finish({ status: "rejected" }),
    );
  });
}

export async function disposeAsyncIterator<T>(iterator: AsyncIterator<T>): Promise<void> {
  try {
    const closing = iterator.return?.();
    if (closing) await settleWithinNextTask(Promise.resolve(closing));
  } catch {}
}

// "interrupted": the signal aborted during a pull; "inactive": the loop guard
// failed before the next pull; "stopped": the receiver declined a value.
export type DrainOutcome = "ended" | "interrupted" | "inactive" | "stopped";

// Pulls values until the stream ends, the signal aborts, `active` turns false
// or `receive` declines one. The iterator is closed unless it ended on its own;
// a pull racing an abort gets one task to report that it ended.
export async function drainUntilAbort<T>(
  iterable: AsyncIterable<T>,
  signal: AbortSignal,
  receive: (value: T) => boolean,
  active: () => boolean = () => true,
): Promise<DrainOutcome> {
  const iterator = iterable[Symbol.asyncIterator]();
  let ended = false;
  try {
    while (!signal.aborted && active()) {
      const pendingNext = Promise.resolve(iterator.next());
      const next = await settleBeforeAbort(pendingNext, signal);
      if (next === ASYNC_OWNERSHIP_RETIRED) {
        const late = await settleWithinNextTask(pendingNext);
        ended = late.status === "fulfilled" && late.value.done === true;
        return "interrupted";
      }
      if (next.done) {
        ended = true;
        return "ended";
      }
      if (!receive(next.value)) return "stopped";
    }
    return "inactive";
  } finally {
    if (!ended) await disposeAsyncIterator(iterator);
  }
}

export async function disposeAsyncIterable<T>(iterable: AsyncIterable<T>): Promise<void> {
  let iterator: AsyncIterator<T>;
  try {
    iterator = iterable[Symbol.asyncIterator]();
  } catch {
    return;
  }
  await disposeAsyncIterator(iterator);
}
