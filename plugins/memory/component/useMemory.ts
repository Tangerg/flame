import { useMemo, useState, useSyncExternalStore } from "react";
import {
  contributionTopic,
  failureText,
  mutationSettlementIsUnknown,
  OperationFailure,
  useContextState,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { bindMemoryOperations } from "./memoryOperations";
import { METHODS } from "./methods";

export type MemoryItem = MethodOutputs[typeof METHODS.list]["rows"][number];
export type Scope = MemoryItem["scope"];
export type Decision = MethodInputs[typeof METHODS.review]["decision"];
type Command = (typeof METHODS)["add" | "update" | "delete" | "review"];

export type Task =
  | { kind: "add"; text: string }
  | { kind: "edit"; item: MemoryItem; text: string }
  | { kind: "delete"; item: MemoryItem };

interface Problem {
  title?: string;
  text?: string;
  /** It is about the text that was entered. */
  field?: boolean;
  /** The memory has become something else since it was read. */
  conflict?: boolean;
  lookupError?: unknown;
}

/** What the command last sent from here is about, until it has succeeded. */
interface Sent {
  id?: string;
  decision?: Decision;
  problem?: Problem;
}

// What the backend refuses, by its codes.
const REVISION_CONFLICT = "revision_conflict";
const REFUSED_TEXT: Readonly<Record<string, string>> = {
  duplicate_content: "refused.duplicate",
  invalid_input: "refused.length",
};
const REFUSED: Readonly<Record<string, string>> = {
  not_found: "refused.gone",
  not_visible: "refused.gone",
  not_pending: "refused.reviewed",
  target_full: "refused.full",
  [REVISION_CONFLICT]: "refused.changed",
};

export function useMemory(context: WorkbenchContext, t: Translate) {
  const operations = useMemo(() => bindMemoryOperations(context), [context]);
  useSyncExternalStore(
    operations.subscribeCommands,
    operations.commandsVersion,
  );
  const command = context.signal.aborted
    ? undefined
    : operations.originalCommand();
  const unconfirmed = command?.state === "recoverable" ? command : undefined;

  // A Session in a Project keeps its memory under that Project, never under the
  // folder it happens to run in.
  const { project, workspace } = context;
  const place = project ? "project" : workspace ? "folder" : undefined;
  const [chosen, setScope] = useState<Scope>("project");
  // With neither there is only what is known about the user.
  const scope = place ? chosen : "user";
  const owner = {
    scope,
    cwd: scope === "user" || project ? "" : (workspace?.hostPath ?? ""),
    ...(scope === "project" && project && { project: project.id }),
  };
  const subject = JSON.stringify(owner);
  const reading = useRuntimeSnapshot(
    context,
    [contributionTopic(context)],
    async (signal) => {
      const items = new Map<string, MemoryItem>();
      let cursor = "";
      do {
        const page = await operations.query(
          METHODS.list,
          { ...owner, cursor },
          signal,
        );
        for (const item of page.rows) items.set(item.id, item);
        cursor = page.nextCursor;
      } while (cursor);
      return { subject, items: [...items.values()] };
    },
    subject,
  );
  const read = reading.value;
  // The other scope's memories stand until this one's have been read.
  const items =
    read?.subject === subject || reading.error === undefined
      ? read?.items
      : undefined;

  const [task, setTask] = useContextState<Task>(context);
  const [sent, setSent] = useContextState<Sent>(context);
  const [said, setSaid] = useContextState<string>(context);
  const [checking, setChecking] = useState(false);
  const concerned = task && task.kind !== "add" ? task.item : undefined;
  const latest = items?.find(({ id }) => id === concerned?.id);
  const content = task && task.kind !== "delete" ? task.text.trim() : "";

  function problemOf(error: unknown): Problem {
    if (mutationSettlementIsUnknown(error)) return { lookupError: error };
    const code = error instanceof OperationFailure ? error.code : undefined;
    if (code && REFUSED_TEXT[code])
      return { text: t(REFUSED_TEXT[code]), field: true };
    if (code && REFUSED[code])
      return { text: t(REFUSED[code]), conflict: code === REVISION_CONFLICT };
    return {
      title: t("change.failed"),
      text: failureText(error, t),
    };
  }

  function settle(method: string, { id, decision }: Sent, output: unknown) {
    if (task?.kind === "add") {
      const { changed } = output as MethodOutputs[typeof METHODS.add];
      if (!changed) {
        setSent({ problem: { text: t("refused.duplicate"), field: true } });
        return;
      }
    }
    const removed = method === METHODS.delete || decision === "reject";
    if (unconfirmed) reading.reload();
    else if (removed || decision)
      reading.adopt(
        (current) =>
          current && {
            ...current,
            items: current.items.flatMap((item) =>
              item.id !== id
                ? item
                : removed
                  ? []
                  : { ...item, status: "active" as const },
            ),
          },
      );
    setSent(undefined);
    setTask(undefined);
    setSaid(t(removed ? "said.removed" : "said.saved"));
  }

  async function follow(
    method: string,
    about: Sent,
    answer: Promise<unknown> | undefined,
  ) {
    if (!answer) return;
    if (!unconfirmed) setSent(about);
    setSaid(undefined);
    try {
      const output = await answer;
      if (!context.signal.aborted) settle(method, about, output);
    } catch (error) {
      setSent({ ...about, problem: problemOf(error) });
    }
  }
  const send = <Method extends Command>(
    method: Method,
    input: MethodInputs[Method],
    about: Sent = {},
  ) => void follow(method, about, operations.submit(method, input));
  const review = ({ id, revision }: MemoryItem, decision: Decision) =>
    send(
      METHODS.review,
      { id, expectedRevision: revision, decision },
      { id, decision },
    );

  // A refusal stops speaking once its reader has moved on.
  const moveOn = () => {
    if (!unconfirmed) setSent(undefined);
  };
  const close = () => {
    moveOn();
    setTask(undefined);
  };

  return {
    place,
    scope,
    setScope(next: Scope) {
      moveOn();
      setScope(next);
    },
    reading,
    items,
    /** Whose memories they are. */
    shown: read?.subject,
    task,
    /** What the task's memory has become meanwhile. */
    latest,
    /** Someone else rewrote it while it was being edited. */
    overtaken:
      task?.kind === "edit" &&
      !!latest &&
      latest.content !== task.item.content &&
      latest.content !== content,
    sent,
    said,
    /** No other command can be sent yet. */
    busy: command !== undefined || checking,
    running: command?.state === "active" && !checking,
    /** The last command's result is unknown; it has to be checked before the next. */
    unanswered: unconfirmed !== undefined || checking,
    checking,
    begin(next: Task) {
      moveOn();
      setTask(next);
    },
    close,
    write(text: string) {
      if (sent?.problem?.field) setSent(undefined);
      setTask((current) =>
        current && current.kind !== "delete" ? { ...current, text } : current,
      );
    },
    save() {
      if (!task || task.kind === "delete") return;
      if (!content)
        setSent({ problem: { text: t("text.required"), field: true } });
      else if (task.kind === "add") send(METHODS.add, { ...owner, content });
      else if (!latest) return;
      else if (content === latest.content) {
        if (latest.status === "pending") review(latest, "approve");
        else close();
      } else {
        const { id, revision } = latest;
        send(
          METHODS.update,
          { id, expectedRevision: revision, content },
          { id },
        );
      }
    },
    remove: ({ id, revision }: MemoryItem) =>
      send(METHODS.delete, { id, expectedRevision: revision }, { id }),
    review,
    pin: ({ id, revision, pinned }: MemoryItem) =>
      send(
        METHODS.update,
        { id, expectedRevision: revision, pinned: !pinned },
        { id },
      ),
    async check() {
      if (!unconfirmed || checking) return;
      setChecking(true);
      await follow(
        unconfirmed.method,
        { ...sent, problem: undefined },
        unconfirmed.recover(),
      );
      setChecking(false);
    },
  };
}

export type MemoryState = ReturnType<typeof useMemory>;
