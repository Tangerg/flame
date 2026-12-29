import { closeFailure, type Lifetime, type CloseOutcome } from "@frame/sdk";

/** Frame owns admission and settlement. The Runtime command owns its identity and retry. */
export function trackComponentWork<P extends Promise<unknown>>(
  lifetime: Lifetime,
  signal: AbortSignal,
  operation: (signal: AbortSignal) => P,
): P {
  signal.throwIfAborted();
  let original!: P;
  let failure: { error: unknown } | undefined;
  void lifetime.withWork(() => {
    try {
      original = operation(signal);
      return original;
    } catch (error) {
      failure = { error };
      throw error;
    }
  });
  if (failure) throw failure.error;
  return original;
}

type Closable = { close(): Promise<CloseOutcome> };

export async function releaseComponent(
  use: Closable,
  flush: () => Promise<void>,
  mount?: Closable,
): Promise<void> {
  const failures: unknown[] = [];
  async function close(owner: Closable) {
    try {
      const failure = closeFailure(await owner.close());
      if (failure) failures.push(failure);
    } catch (error) {
      failures.push(error);
    }
  }
  if (mount) await close(mount);
  await close(use);
  try {
    await flush();
  } catch (error) {
    failures.push(error);
  }
  if (failures.length) throw new AggregateError(failures, "Component retirement reported errors");
}
