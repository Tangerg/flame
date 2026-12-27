import {
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  METHODS as DECLARATIONS,
  type MethodInputs,
  type MethodOutputs,
} from "./methods.generated";
import { METHODS } from "../contracts/methods";
import type { CommandMethod } from "./types";
import type { DeliverableOperations } from "./operations";

const commandMethods = (
  Object.keys(DECLARATIONS) as Array<keyof typeof DECLARATIONS>
).filter(
  (method): method is CommandMethod => DECLARATIONS[method].kind === "command",
);

interface CommandEffect {
  notice?:
    | "asset"
    | "revision"
    | "preview.ready"
    | "review.recorded"
    | "remove.deleted"
    | "import.discarded";
  reload: "views" | "uploads" | "none";
  // Commands that author a document carry the current project scope.
  scoped?: true;
}

export const COMMAND_EFFECTS: Record<CommandMethod, CommandEffect> = {
  [METHODS.create]: {
    notice: "revision",
    reload: "views",
    scoped: true,
  },
  [METHODS.import]: {
    notice: "revision",
    reload: "views",
    scoped: true,
  },
  [METHODS.copy]: {
    notice: "revision",
    reload: "views",
    scoped: true,
  },
  [METHODS.updateCells]: { notice: "revision", reload: "views" },
  [METHODS.edit]: { notice: "revision", reload: "views" },
  [METHODS.recalculate]: {
    notice: "revision",
    reload: "views",
  },
  [METHODS.restore]: { notice: "revision", reload: "views" },
  [METHODS.comment]: { reload: "views" },
  [METHODS.reply]: { reload: "views" },
  [METHODS.resolve]: { reload: "views" },
  [METHODS.reopen]: { reload: "views" },
  [METHODS.suggest]: { reload: "views" },
  [METHODS.settle]: { reload: "views" },
  [METHODS.export]: { notice: "asset", reload: "none" },
  [METHODS.render]: { notice: "preview.ready", reload: "views" },
  [METHODS.review]: { notice: "review.recorded", reload: "views" },
  [METHODS.remove]: { notice: "remove.deleted", reload: "views" },
  [METHODS.discard]: { notice: "import.discarded", reload: "uploads" },
  [METHODS.upload]: { reload: "uploads" },
  [METHODS.append]: { reload: "none" },
};

export function useDeliverableCommands({
  operations,
  signal,
  scoped,
  documentTitle,
  settle,
  canceled,
  fail,
}: {
  operations: DeliverableOperations;
  signal: AbortSignal;
  scoped: { project?: string };
  documentTitle(id: string): string | undefined;
  settle(
    method: CommandMethod,
    id: string,
    result: unknown,
    followUp?: () => void,
  ): void;
  canceled(method: CommandMethod): void;
  fail(error: unknown, method: CommandMethod): void;
}) {
  const version = useSyncExternalStore(
    operations.subscribeCommands,
    operations.commandsVersion,
  );
  const originals = useMemo(
    () => (signal.aborted ? [] : operations.commands(...commandMethods)),
    [operations, signal, version],
  );
  const authored = useRef(new Map<string, string | undefined>());
  const [errors, setErrors] = useState<
    ReadonlyMap<
      string,
      { action: "submit" | "recover" | "retire"; cause: unknown }
    >
  >(() => new Map());
  useEffect(() => {
    const keys = new Set(originals.map((command) => command.idempotencyKey));
    setErrors((previous) => {
      const retained = new Map([...previous].filter(([key]) => keys.has(key)));
      return retained.size === previous.size ? previous : retained;
    });
  }, [originals]);

  function originalCommand(id: string, method: CommandMethod) {
    return operations
      .commands(method)
      .find((command) => command.idempotencyKey === id);
  }

  function reportFailure(
    id: string,
    method: CommandMethod,
    error: unknown,
    action: "submit" | "recover" | "retire",
  ) {
    if (originalCommand(id, method)?.state === "recoverable") {
      const cause = (error instanceof Error && error.cause) || error;
      setErrors((previous) => new Map(previous).set(id, { action, cause }));
    } else fail(error, method);
  }

  async function observe<T>(
    id: string,
    method: CommandMethod,
    attempt: () => Promise<T>,
    action: "submit" | "recover",
    onConfirmed?: (result: T) => void,
  ): Promise<T | undefined> {
    let result: T;
    try {
      result = await attempt();
    } catch (error) {
      if (!signal.aborted) reportFailure(id, method, error, action);
      return;
    }
    if (signal.aborted) return;
    onConfirmed?.(result);
    return result;
  }

  async function run<K extends CommandMethod>(
    method: K,
    input: MethodInputs[K],
    onConfirmed?: (value: MethodOutputs[K]) => void,
    onSubmitted?: (id: string) => void,
  ) {
    if (signal.aborted) return;
    try {
      const original = operations.commands(...commandMethods);
      if (
        method === METHODS.discard
          ? original.some((command) => command.method === method)
          : original.length > 0
      )
        return;
      const result = operations.command(
        method,
        COMMAND_EFFECTS[method].scoped ? { ...input, ...scoped } : input,
      );
      const id = result.idempotencyKey;
      const confirm = (value: MethodOutputs[K]) =>
        settle(method, id, value, onConfirmed && (() => onConfirmed(value)));
      const stop = operations.observeRecovery(
        method,
        id,
        (resolution) => {
          authored.current.delete(id);
          if (resolution.type === "confirmed") confirm(resolution.output);
        },
        signal,
      );
      const title =
        "title" in input
          ? input.title
          : "id" in input
            ? documentTitle(input.id)
            : undefined;
      authored.current.set(id, title);
      onSubmitted?.(id);
      try {
        return await observe(
          id,
          method,
          () => result,
          "submit",
          (value) => {
            stop();
            authored.current.delete(id);
            confirm(value);
          },
        );
      } finally {
        if (
          authored.current.has(id) &&
          (signal.aborted || !originalCommand(id, method))
        ) {
          authored.current.delete(id);
          stop();
        }
      }
    } catch (error) {
      if (!signal.aborted) fail(error, method);
    }
  }

  async function recover(id: string, method: CommandMethod) {
    if (signal.aborted) return;
    try {
      const original = originalCommand(id, method);
      if (original?.state !== "recoverable") return;
      await observe<MethodOutputs[CommandMethod]>(
        id,
        method,
        () => original.recover(signal),
        "recover",
        authored.current.has(id)
          ? undefined
          : (value) => settle(method, id, value),
      );
    } catch (error) {
      if (!signal.aborted) fail(error, method);
    }
  }

  async function retire(id: string, method: CommandMethod) {
    if (signal.aborted) return;
    try {
      const original = originalCommand(id, method);
      if (original?.state !== "recoverable") return;
      try {
        await original.retire(signal);
        if (!signal.aborted) canceled(method);
      } catch (error) {
        if (!signal.aborted) reportFailure(id, method, error, "retire");
      }
    } catch (error) {
      if (!signal.aborted) fail(error, method);
    }
  }

  return {
    commands: originals.map(({ idempotencyKey: id, method, state }) => ({
      id,
      method,
      state,
      title: authored.current.get(id),
      error: state === "recoverable" ? errors.get(id) : undefined,
    })),
    blocked: originals.length > 0,
    run,
    recover,
    retire,
  };
}
