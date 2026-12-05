import {
  isErrorType,
  RpcError,
  RpcProtocolError,
  RpcTransportError,
  RpcCancellationError,
} from "./errors";

export interface MutationAttemptOptions {
  signal?: AbortSignal;
}

export interface MutationPromise<T> extends Promise<T> {
  // A mutation handle is issued only after its original command is staged.
  readonly idempotencyKey: string;
  retry(options?: MutationAttemptOptions): MutationPromise<T>;
}

export function mutationHandle<T>(
  promise: Promise<T>,
  idempotencyKey: string,
  retry: MutationPromise<T>["retry"],
): MutationPromise<T> {
  return Object.defineProperties(promise, {
    idempotencyKey: { enumerable: true, value: idempotencyKey },
    retry: { enumerable: true, value: retry },
  }) as MutationPromise<T>;
}

export function observedMutation<T>(idempotencyKey: string, result: T): MutationPromise<T> {
  const handle: MutationPromise<T> = mutationHandle(
    Promise.resolve(result),
    idempotencyKey,
    () => handle,
  );
  return handle;
}

type MutationExecution<T> = (idempotencyKey: string, options: MutationAttemptOptions) => Promise<T>;

export class MutationLookupError extends Error {
  override readonly name = "MutationLookupError";
  constructor(cause: unknown) {
    super("command acceptance lookup failed", { cause });
  }
}

export function mutationSettlementIsUnknown(error: unknown): boolean {
  if (error instanceof RpcError && error.recordedOutcome) return false;
  if (error instanceof MutationLookupError) return true;
  if (error instanceof RpcProtocolError) return true;
  // HTTP admission failure cannot settle an earlier dispatch under this identity.
  if (error instanceof RpcTransportError) return true;
  // These responses do not settle the original command. Preserve its identity for
  // explicit recovery.
  return (
    isErrorType(error, "idempotency_in_progress") ||
    isErrorType(error, "internal_error") ||
    isErrorType(error, "idempotency_conflict") ||
    isErrorType(error, "idempotency_store_mismatch")
  );
}

export function createMutationPromise<T>(
  execute: MutationExecution<T>,
  idempotencyKey: string,
  options: MutationAttemptOptions = {},
): MutationPromise<T> {
  const promise = Promise.resolve().then(() => {
    if (options.signal?.aborted) throw new RpcCancellationError(options.signal.reason);
    return execute(idempotencyKey, options);
  });
  return mutationHandle(promise, idempotencyKey, (retryOptions = options) =>
    createMutationPromise(execute, idempotencyKey, retryOptions),
  );
}
