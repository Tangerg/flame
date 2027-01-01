import { useState } from "react";
import { useCommands } from "@flame/component-sdk";
import {
  METHODS as DECLARATIONS,
  type MethodInputs,
  type MethodOutputs,
} from "./methods.generated";
import { METHODS } from "../contracts/methods";
import type { CommandMethod, CommandSubject } from "./types";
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

type CommandAction = "submit" | "recover" | "retire";

/** What this page knows of a command beyond its record. */
interface CommandNote {
  /** Set for a command that was sent from here. */
  sent?: { subject?: CommandSubject };
  error?: { action: CommandAction; cause: unknown };
}

export function useDeliverableCommands({
  operations,
  signal,
  scoped,
  findDocument,
  settle,
  canceled,
  fail,
}: {
  operations: DeliverableOperations;
  signal: AbortSignal;
  scoped: { project?: string };
  findDocument(id: string): CommandSubject | undefined;
  settle(
    method: CommandMethod,
    id: string,
    result: unknown,
    followUp?: () => void,
  ): void;
  canceled(method: CommandMethod): void;
  fail(error: unknown, method: CommandMethod, subject?: CommandSubject): void;
}) {
  const originals = useCommands({ signal }, operations, commandMethods);
  const [notes, setNotes] = useState<ReadonlyMap<string, CommandNote>>(
    () => new Map(),
  );
  const note = (id: string, said: CommandNote) =>
    setNotes((current) => new Map(current).set(id, said));
  const forget = (id: string) =>
    setNotes((current) => {
      const rest = new Map(current);
      return rest.delete(id) ? rest : current;
    });

  function originalCommand(id: string, method: CommandMethod) {
    return operations
      .commands(method)
      .find((command) => command.idempotencyKey === id);
  }

  // A command that is still recorded may yet succeed, so its failure stands
  // beside it. One that is gone has failed for good.
  function failed(
    id: string,
    method: CommandMethod,
    action: CommandAction,
    error: unknown,
    sent: CommandNote["sent"],
  ) {
    if (originalCommand(id, method)) {
      const cause = (error instanceof Error && error.cause) || error;
      note(id, { sent, error: { action, cause } });
    } else {
      forget(id);
      fail(error, method, sent?.subject);
    }
  }

  async function run<K extends CommandMethod>(
    method: K,
    input: MethodInputs[K],
    onConfirmed?: (value: MethodOutputs[K]) => void,
    onSubmitted?: (id: string) => void,
  ): Promise<MethodOutputs[K] | undefined> {
    if (signal.aborted) return;
    // One at a time; an upload may be discarded beside another command.
    const rivals = method === METHODS.discard ? [method] : commandMethods;
    if (operations.commands(...rivals).length) return;
    const scopedInput = COMMAND_EFFECTS[method].scoped
      ? { ...input, ...scoped }
      : input;
    let answer: ReturnType<typeof operations.command<K>>;
    try {
      answer = operations.command(method, scopedInput);
    } catch (error) {
      fail(error, method);
      return;
    }
    const id = answer.idempotencyKey;
    const confirm = (value: MethodOutputs[K]) =>
      settle(method, id, value, onConfirmed && (() => onConfirmed(value)));
    const stop = operations.observeRecovery(
      method,
      id,
      (resolution) => {
        forget(id);
        if (resolution.type === "confirmed") confirm(resolution.output);
      },
      signal,
    );
    const subject =
      "title" in input
        ? { title: input.title }
        : "id" in input
          ? findDocument(input.id)
          : undefined;
    const sent = { subject };
    note(id, { sent });
    onSubmitted?.(id);
    let output: MethodOutputs[K];
    try {
      output = await answer;
    } catch (error) {
      if (signal.aborted) return;
      if (!originalCommand(id, method)) stop();
      failed(id, method, "submit", error, sent);
      return;
    }
    stop();
    if (signal.aborted) return;
    forget(id);
    confirm(output);
    return output;
  }

  async function recover(id: string, method: CommandMethod) {
    if (signal.aborted) return;
    const original = originalCommand(id, method);
    if (original?.state !== "recoverable") return;
    const sent = notes.get(id)?.sent;
    let output: MethodOutputs[CommandMethod];
    try {
      output = await original.recover(signal);
    } catch (error) {
      if (!signal.aborted) failed(id, method, "recover", error, sent);
      return;
    }
    // What was sent here is settled where it was sent.
    if (signal.aborted || sent) return;
    forget(id);
    settle(method, id, output);
  }

  async function retire(id: string, method: CommandMethod) {
    if (signal.aborted) return;
    const original = originalCommand(id, method);
    if (original?.state !== "recoverable") return;
    try {
      await original.retire(signal);
    } catch (error) {
      const sent = notes.get(id)?.sent;
      if (!signal.aborted) failed(id, method, "retire", error, sent);
      return;
    }
    if (signal.aborted) return;
    forget(id);
    canceled(method);
  }

  return {
    commands: originals.map(({ idempotencyKey: id, method, state }) => ({
      id,
      method,
      state,
      title: notes.get(id)?.sent?.subject?.title,
      error: state === "recoverable" ? notes.get(id)?.error : undefined,
    })),
    blocked: originals.length > 0,
    run,
    recover,
    retire,
  };
}
