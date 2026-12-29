import { MutationLookupError, type MutationPromise } from "./mutation";

const MUTATION_ATTEMPT_TIMEOUT_MS = 30_000;
const MAXIMUM_MUTATION_ATTEMPT_TIMEOUT_MS = 2 ** 31 - 1;

export class MutationSettlementClosedError extends Error {
  override readonly name = "MutationSettlementClosedError";

  constructor() {
    super("Mutation settlement owner is closed");
  }
}

interface MutationSettleOptions<T> {
  parent?: AbortSignal;
  timeoutMs?: number;
  onCommand?: (command: MutationPromise<T>) => void;
}

function projectMutation<T>(
  settlement: Promise<T>,
  command: MutationPromise<T>,
  onCommand: MutationSettleOptions<T>["onCommand"],
): Promise<T> {
  try {
    onCommand?.(command);
  } catch (cause) {
    // A projection failure cannot orphan a dispatched command or its deadline.
    return settlement.then(
      () => {
        throw cause;
      },
      (error: unknown) => {
        throw new AggregateError([cause, error], "mutation identity observer failed", { cause });
      },
    );
  }
  return settlement;
}

export interface MutationSettler {
  settle<T>(
    open: (signal: AbortSignal) => MutationPromise<T>,
    options?: MutationSettleOptions<T>,
  ): Promise<T>;
  dispose(): void;
}

export function createMutationSettler(): MutationSettler {
  const lifetime = new AbortController();

  return {
    settle<T>(
      open: (signal: AbortSignal) => MutationPromise<T>,
      options: MutationSettleOptions<T> = {},
    ): Promise<T> {
      if (lifetime.signal.aborted) return Promise.reject(lifetime.signal.reason);
      const timeoutMs = options.timeoutMs ?? MUTATION_ATTEMPT_TIMEOUT_MS;
      if (
        !Number.isInteger(timeoutMs) ||
        timeoutMs <= 0 ||
        timeoutMs > MAXIMUM_MUTATION_ATTEMPT_TIMEOUT_MS
      ) {
        return Promise.reject(
          new RangeError("mutation attempt timeout must be within the platform timer range"),
        );
      }
      const ownership = options.parent
        ? AbortSignal.any([options.parent, lifetime.signal])
        : lifetime.signal;
      if (ownership.aborted) return Promise.reject(ownership.reason);
      const controller = new AbortController();
      const stopped = Promise.withResolvers<never>();
      // open() can throw synchronously, before there is a mutation to race.
      void stopped.promise.catch(() => {});
      const cancel = (reason: unknown) => {
        controller.abort(reason);
        stopped.reject(reason);
      };
      const onAbort = () => cancel(ownership.reason);
      ownership.addEventListener("abort", onAbort, { once: true });
      const timer = setTimeout(() => {
        const cause = new DOMException("Mutation attempt timed out", "TimeoutError");
        controller.abort(cause);
        stopped.reject(new MutationLookupError(cause));
      }, timeoutMs);
      const release = () => {
        clearTimeout(timer);
        ownership.removeEventListener("abort", onAbort);
      };
      let command: MutationPromise<T>;
      try {
        command = open(controller.signal);
      } catch (error) {
        release();
        return Promise.reject(error);
      }
      const settlement = Promise.race([command, stopped.promise]).finally(release);
      return projectMutation(settlement, command, options.onCommand);
    },
    dispose(): void {
      if (!lifetime.signal.aborted) lifetime.abort(new MutationSettlementClosedError());
    },
  };
}
