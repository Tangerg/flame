import { useMemo, useSyncExternalStore } from "react";
import type { ComponentLifetime } from "./operations";

interface Journal {
  commandsVersion(): number;
  subscribeCommands(listener: () => void): () => void;
}

// The journal changes in place. React needs one answer for as long as nothing
// has changed, and none from a view that is being retired.
function snapshotOf<T>(journal: Journal, signal: AbortSignal, read: () => T) {
  let version: number | undefined;
  let answer: T;
  return () => {
    if (signal.aborted) return;
    const current = journal.commandsVersion();
    if (version !== current) {
      answer = read();
      version = current;
    }
    return answer;
  };
}

/** The command of one editing intent that nothing has settled yet. */
export function useOriginalCommand<Command>(
  { signal }: Pick<ComponentLifetime, "signal">,
  author: Journal & { originalCommand(): Command | undefined },
): Command | undefined {
  const snapshot = useMemo(
    () => snapshotOf(author, signal, author.originalCommand),
    [author, signal],
  );
  return useSyncExternalStore(author.subscribeCommands, snapshot);
}

const NONE: readonly never[] = [];

/** The commands of these methods that nothing has settled yet. */
export function useCommands<
  Command extends { readonly method: string },
  Method extends Command["method"],
>(
  { signal }: Pick<ComponentLifetime, "signal">,
  operations: Journal & {
    commands(...methods: readonly NoInfer<Method>[]): readonly Command[];
  },
  methods: readonly Method[],
) {
  const names = methods.join(" ");
  const snapshot = useMemo(
    () =>
      snapshotOf(
        operations,
        signal,
        () =>
          operations.commands(
            ...(names.split(" ") as Method[]),
          ) as readonly Extract<Command, { readonly method: Method }>[],
      ),
    [operations, signal, names],
  );
  return useSyncExternalStore(operations.subscribeCommands, snapshot) ?? NONE;
}
