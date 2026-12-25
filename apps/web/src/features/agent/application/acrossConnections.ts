import { MutationLookupError, RpcConnectionError } from "@flame/runtime-client";
import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { settleBeforeAbort } from "@/lib/asyncOwnership";

type Connection = AgentDependencies["connection"];
type Generation = RuntimeConnectionGeneration | null;

export function lineWentDown(error: unknown): boolean {
  const cause = error instanceof MutationLookupError ? error.cause : error;
  return cause instanceof RpcConnectionError;
}

/** Whether nothing but its connection stopped what began on it. */
export function lostConnection(
  connection: Connection,
  generation: Generation,
  error: unknown,
): boolean {
  if (generation && lineWentDown(error)) connection.reportConnectionLoss(generation);
  return !generation || connection.connectionGeneration() !== generation;
}

async function connectionAfter(
  connection: Connection,
  lost: Generation,
  signal: AbortSignal,
): Promise<void> {
  const { promise, resolve } = Promise.withResolvers<void>();
  const check = () => {
    const current = connection.connectionGeneration();
    if (current && current !== lost) resolve();
  };
  const leave = connection.subscribeConnection(check);
  try {
    check();
    await settleBeforeAbort(promise, signal);
  } finally {
    leave();
  }
}

/** Repeats a step that lost its connection on the next one. */
export async function acrossConnections<T>(
  connection: Connection,
  owner: AgentCommandOwner,
  step: () => Promise<T>,
): Promise<T> {
  for (;;) {
    const generation = connection.connectionGeneration();
    try {
      return await owner.run(step);
    } catch (error) {
      owner.assertCurrent();
      if (!lostConnection(connection, generation, error)) throw error;
      await owner.run((signal) => connectionAfter(connection, generation, signal));
    }
  }
}
