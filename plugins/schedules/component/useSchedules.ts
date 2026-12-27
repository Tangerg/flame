import { useMemo, useState, useSyncExternalStore } from "react";
import { compareJSONNumbers } from "@frame/sdk/json";
import {
  contributionTopic,
  failureText,
  mutationSettlementIsUnknown,
  OperationFailure,
  problemText,
  useContextState,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { changesTo, fieldsOf, type Fields, type Schedule } from "./fields";
import { METHODS } from "./methods";
import { bindScheduleOperations } from "./scheduleCommands";

type Command = (typeof METHODS)["create" | "update" | "delete" | "runNow"];

export type Task =
  | { kind: "add"; initial: Fields }
  | { kind: "edit" | "delete"; item: Schedule };

interface Problem {
  title?: string;
  text?: string;
  field?: keyof Fields;
  /** The schedule has become something else since it was read. */
  conflict?: boolean;
  lookupError?: unknown;
}

/** The command last sent from here, until it has succeeded. */
interface Sent {
  method: Command;
  id?: string;
  /** The open dialog sent it. */
  fromTask?: boolean;
  problem?: Problem;
  /** Where the work it started can be followed. */
  sessionId?: string;
}

// What the backend refuses, by its codes.
const REVISION_CONFLICT = "revision";
const REFUSED: Readonly<Record<string, string>> = {
  [REVISION_CONFLICT]: "refused.changed",
  not_found: "refused.gone",
};
const REFUSED_FIELDS: Readonly<Record<string, keyof Fields>> = {
  instructions: "instructions",
  invalid_cron: "cron",
  invalid_time_zone: "timeZone",
  invalid_project: "projectId",
  workspace: "cwd",
  model: "modelSelection",
  model_input: "modelSelection",
};

export function useSchedules(
  context: WorkbenchContext,
  t: Translate,
  projectId?: string,
) {
  const operations = useMemo(() => bindScheduleOperations(context), [context]);
  useSyncExternalStore(
    operations.subscribeCommands,
    operations.commandsVersion,
  );
  const command = context.signal.aborted
    ? undefined
    : operations.originalCommand();
  const unconfirmed = command?.state === "recoverable" ? command : undefined;

  async function listed(signal: AbortSignal) {
    const items = new Map<string, Schedule>();
    let cursor = "";
    do {
      const page = await operations.query(
        METHODS.list,
        { cursor, projectId },
        signal,
      );
      for (const item of page.rows) items.set(item.id, item);
      cursor = page.nextCursor;
    } while (cursor);
    return [...items.values()];
  }
  const reading = useRuntimeSnapshot(
    context,
    projectId
      ? [contributionTopic(context)]
      : [contributionTopic(context), { name: "projects" }],
    async (signal) => {
      const [items, projects] = await Promise.all([
        listed(signal),
        projectId
          ? []
          : context.runtime.projects.list({}, signal).autoPagingToArray(),
      ]);
      return { items, projects };
    },
  );
  const items = reading.value?.items;

  const [task, setTask] = useContextState<Task>(context);
  const [sent, setSent] = useContextState<Sent>(context);
  const [said, setSaid] = useContextState<string>(context);
  const [checking, setChecking] = useState(false);
  const concerned = task && task.kind !== "add" ? task.item : undefined;
  const latest = items?.find(({ id }) => id === concerned?.id);

  function problemOf(error: unknown, method: Command): Problem {
    if (mutationSettlementIsUnknown(error)) return { lookupError: error };
    const code = error instanceof OperationFailure ? error.code : undefined;
    const field = code && REFUSED_FIELDS[code];
    if (field) return { text: t(`refused.${field}`), field };
    if (code && REFUSED[code])
      return { text: t(REFUSED[code]), conflict: code === REVISION_CONFLICT };
    const running = method === METHODS.runNow;
    return {
      title: t(running ? "run.failed" : "change.failed"),
      // The backend passes on what Runtime said about a run that was asked for.
      text:
        running && error instanceof OperationFailure
          ? problemText({ code: error.code, message: error.message }, t)
          : failureText(error, t),
    };
  }

  function settle(about: Sent, output: MethodOutputs[Command]) {
    if ("sessionId" in output) {
      setSent({ ...about, sessionId: output.sessionId, problem: undefined });
      return;
    }
    const { id } = output;
    const saved = "cron" in output ? output : undefined;
    if (unconfirmed) reading.reload();
    else
      reading.adopt((current) => {
        if (!current) return;
        const { items } = current;
        if (!saved)
          return { ...current, items: items.filter((item) => item.id !== id) };
        const existing = items.find((item) => item.id === id);
        if (!existing)
          return about.method === METHODS.create
            ? { ...current, items: [saved, ...items] }
            : current;
        if (compareJSONNumbers(existing.revision, saved.revision) >= 0)
          return current;
        const { latestRun, latestRefusal } = existing;
        return {
          ...current,
          items: items.map((item) =>
            item === existing ? { ...saved, latestRun, latestRefusal } : item,
          ),
        };
      });
    // A row may have sent another one meanwhile.
    setSent((current) => (current === about ? undefined : current));
    if (!about.fromTask) return;
    setTask(undefined);
    setSaid(t(saved ? "said.saved" : "said.deleted"));
  }

  async function follow(
    about: Sent,
    answer: Promise<MethodOutputs[Command]> | undefined,
  ) {
    if (!answer) return;
    try {
      const output = await answer;
      if (!context.signal.aborted) settle(about, output);
    } catch (error) {
      setSent({ ...about, problem: problemOf(error, about.method) });
    }
  }

  // The backend answers one command at a time, and any view may have sent it.
  async function turn() {
    while (
      !context.signal.aborted &&
      operations.originalCommand()?.state === "active"
    )
      await new Promise<void>((resolve) => {
        const stop = operations.subscribeCommands(() => {
          stop();
          resolve();
        });
      });
  }
  async function send<Method extends Command>(
    method: Method,
    input: MethodInputs[Method],
    concerning: Omit<Sent, "method">,
  ) {
    const about = { ...concerning, method };
    setSent(about);
    setSaid(undefined);
    await turn();
    if (!context.signal.aborted)
      await follow(about, operations.submit(method, input));
  }

  // A refusal stops speaking once its reader has moved on.
  const moveOn = () => {
    if (!unconfirmed) setSent(undefined);
  };
  const close = () => {
    moveOn();
    setTask(undefined);
  };

  return {
    reading,
    items,
    projects: reading.value?.projects ?? [],
    task,
    /** What the task's schedule has become meanwhile. */
    latest,
    sent,
    said,
    /** No command can be sent from a dialog yet. */
    busy: command !== undefined || checking,
    /** The open dialog waits for its command. */
    running: !!sent?.fromTask && !sent.problem && !checking,
    /** The last command's result is unknown; it has to be checked before the next. */
    unanswered: unconfirmed !== undefined || checking,
    checking,
    begin(next: Task) {
      moveOn();
      setTask(next);
    },
    close,
    /** The fields a refusal is about are being written again. */
    amend(fields: Partial<Fields>) {
      const refused = sent?.problem?.field;
      if (refused && refused in fields) setSent(undefined);
    },
    save(fields: Fields) {
      if (!task || task.kind === "delete") return;
      const method = task.kind === "edit" ? METHODS.update : METHODS.create;
      if (!fields.instructions) {
        setSent({
          method,
          fromTask: true,
          problem: {
            text: t("refused.instructions"),
            field: "instructions",
          },
        });
      } else if (task.kind === "add") {
        void send(
          METHODS.create,
          { ...fields, enabled: true },
          { fromTask: true },
        );
      } else if (latest) {
        const { id, revision } = latest;
        const changes = changesTo(fieldsOf(latest), fields);
        if (Object.keys(changes).length === 0) close();
        else
          void send(
            METHODS.update,
            { id, expectedRevision: revision, ...changes },
            { id, fromTask: true },
          );
      }
    },
    remove: ({ id, revision }: Schedule) =>
      void send(
        METHODS.delete,
        { id, expectedRevision: revision },
        { id, fromTask: true },
      ),
    enable: ({ id, revision }: Schedule, enabled: boolean) =>
      send(METHODS.update, { id, expectedRevision: revision, enabled }, { id }),
    run: ({ id }: Schedule) => void send(METHODS.runNow, { id }, { id }),
    async check() {
      if (!unconfirmed || checking) return;
      const about = {
        ...sent,
        method: unconfirmed.method as Command,
      };
      setChecking(true);
      setSent(about);
      await follow(
        about,
        unconfirmed.recover() as Promise<MethodOutputs[Command]>,
      );
      setChecking(false);
    },
  };
}

export type SchedulesState = ReturnType<typeof useSchedules>;
