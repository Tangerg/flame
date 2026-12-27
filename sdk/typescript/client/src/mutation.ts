import type { CommandDecision, CommandLookup } from "@flame/runtime-client/wire";
import { RpcError, RpcProtocolError, RpcTransportError, RpcCancellationError } from "./errors";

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

export function observedMutation<T>(idempotencyKey: string, result: () => T): MutationPromise<T> {
  const handle: MutationPromise<T> = mutationHandle(
    Promise.resolve().then(result),
    idempotencyKey,
    () => handle,
  );
  return handle;
}

type MutationExecution<T> = (idempotencyKey: string, options: MutationAttemptOptions) => Promise<T>;

export class MutationLookupError extends Error {
  override readonly name = "MutationLookupError";
  constructor(
    cause: unknown,
    readonly evidence?: CommandDecision | CommandLookup,
  ) {
    super(
      evidence
        ? "Command result is not available: " + evidence.state
        : "command acceptance lookup failed",
      { cause },
    );
  }
  static observed(evidence: CommandDecision | CommandLookup) {
    return new MutationLookupError(evidence, evidence);
  }
}

export function refusalRegistration(error: RpcError | RpcTransportError): boolean | undefined {
  if (error instanceof RpcError) return error.data.recorded;
  if (error.status !== undefined && error.status < 500) return error.problem?.failure.recorded;
}

export function isUnrecordedRefusal(error: unknown): error is RpcError | RpcTransportError {
  return (
    (error instanceof RpcError || error instanceof RpcTransportError) &&
    refusalRegistration(error) === false
  );
}

export function mutationSettlementIsUnknown(error: unknown): boolean {
  if (error instanceof RpcError || error instanceof RpcTransportError)
    return refusalRegistration(error) === undefined;
  return error instanceof MutationLookupError || error instanceof RpcProtocolError;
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
