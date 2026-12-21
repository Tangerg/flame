import { RealmError } from "@frame/runtime/browser";
import { mutationSettlementIsUnknown, type FlameClient } from "@flame/runtime-client";
import type { AcquireComponentRequest } from "@flame/runtime-client/wire";
import { closeFailure, type Lifetime, type CloseOutcome } from "@frame/sdk/lifetime";

// Frame owns admission and settlement. The Runtime command owns its identity and retry.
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

// The owner signal survives the mount, so Frame can accept the original
// grant even if its caller disappears. A new grant would owe a second proof.
export async function acquireComponent(
  channel: () => FlameClient,
  namespace: string,
  request: AcquireComponentRequest,
  credential: string,
  signal: AbortSignal,
) {
  const idempotencyKey = crypto.randomUUID();
  const acquire = () => channel().host.acquire(request, { credential, idempotencyKey, signal });
  try {
    return await acquire();
  } catch (error) {
    if (!mutationSettlementIsUnknown(error)) throw error;
    try {
      const evidence = await channel().commands.get(
        { key: idempotencyKey, includeResult: false },
        signal,
      );
      const { receipt } = evidence;
      if (
        evidence.key !== idempotencyKey ||
        (receipt &&
          (receipt.key !== idempotencyKey ||
            receipt.scope !== namespace ||
            receipt.method !== "host.acquire"))
      ) {
        throw new RealmError(
          "contract_mismatch",
          "control receipt does not identify the acquisition",
        );
      }
      if (evidence.state === "retired" || evidence.state === "rejected") throw error;
      if (evidence.state === "expired")
        throw new RealmError("reload_required", "control receipt expired");
      const original = await acquire();
      if (
        evidence.state === "accepted" &&
        !receipt?.refs.some((ref) => ref.type === "Use" && ref.id === original.grant.id)
      ) {
        throw new RealmError("contract_mismatch", "Frame returned a different Use");
      }
      return original;
    } catch (cause) {
      if (cause === error) throw error;
      throw new RealmError(
        "reload_required",
        "the original Realm must clean up an unconfirmed acquisition",
        { cause },
      );
    }
  }
}

type Closable = { close(): Promise<CloseOutcome> };

export async function releaseComponent(
  use: Closable,
  flush: () => Promise<void>,
  mount?: Closable,
): Promise<void> {
  const failures: unknown[] = [];
  async function close(label: string, owner: Closable) {
    try {
      const outcome = await owner.close();
      const failure = closeFailure(outcome);
      if (failure) {
        failures.push(new Error(`${label}: ${JSON.stringify(outcome)}`, { cause: failure }));
      }
    } catch (error) {
      failures.push(error);
    }
  }
  if (mount) await close("component mount", mount);
  await close("component use", use);
  try {
    await flush();
  } catch (error) {
    failures.push(error);
  }
  if (failures.length) throw new AggregateError(failures, "Component retirement reported errors");
}
