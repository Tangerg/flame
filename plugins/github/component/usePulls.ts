import {
  snapshotWithdrawn,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { METHODS } from "./methods";
import type { Operations, Pull } from "./operations";
import { pullKey, type Reference } from "./references";

export interface PullReading {
  pull?: Pull;
  error?: unknown;
}

/** What GitHub says of the pull requests now, each on its own. */
export function usePulls(
  context: WorkbenchContext,
  operations: Operations,
  references: readonly Reference[],
) {
  const pulls = new Map(
    references.map((reference) => [pullKey(reference), reference]),
  );
  return useRuntimeSnapshot<ReadonlyMap<string, PullReading>>(
    context,
    [],
    async (signal, previous) => {
      const read = async (
        key: string,
        { repository, number }: Reference,
      ): Promise<PullReading> => {
        try {
          const input = { repository, number };
          return { pull: await operations.query(METHODS.pull, input, signal) };
        } catch (error) {
          signal.throwIfAborted();
          if (snapshotWithdrawn(error)) return { error };
          return { pull: previous?.get(key)?.pull, error };
        }
      };
      return new Map(
        await Promise.all(
          [...pulls].map(
            async ([key, reference]) =>
              [key, await read(key, reference)] as const,
          ),
        ),
      );
    },
    { refreshOn: [...pulls.keys()].join(" ") },
  );
}
