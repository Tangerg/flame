import { useMemo, useState, useSyncExternalStore } from "react";
import { compareJSONNumbers } from "@frame/sdk/json";
import {
  bindOperations,
  contributionTopic,
  failureText,
  mutationSettlementIsUnknown,
  OperationFailure,
  useContextState,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { asSessionId, RpcError } from "@flame/runtime-client";
import type { Run } from "@flame/runtime-client/wire";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "./methods";

export type Settings = MethodOutputs[typeof METHODS.get];
export type Status = MethodOutputs[typeof METHODS.status];
export type Observation = MethodOutputs[typeof METHODS.events][number];
export type Trigger = NonNullable<
  MethodInputs[typeof METHODS.configure]["trigger"]
>;

/** Where a rule's work goes: on with one Session, or a new one each time. */
export type Destination = Pick<
  Trigger,
  | "workspaceId"
  | "workspace"
  | "projectId"
  | "targetSessionId"
  | "provider"
  | "model"
  | "reasoningEffort"
>;

export interface FileWatchRead {
  settings: Settings;
  status: Status;
  observations: readonly Observation[];
  /** The title of the rule's Session when it is not this one; null once deleted. */
  session?: string | null;
}

/** What a dialog is about, and the revision its command replaces. */
export type Task = { revision: Settings["revision"] } & (
  | { kind: "edit"; rule?: Trigger; destinations: readonly Destination[] }
  | { kind: "stop"; title: string }
);

interface Problem {
  text?: string;
  lookupError?: unknown;
  conflict?: boolean;
}

const REVISION_CONFLICT = "revision_conflict";

function isDeleted(error: unknown) {
  return error instanceof RpcError && error.data.code === "not_found";
}

/** The Session the person is in, as a rule's destination. */
export function currentDestination({
  sessionId,
  project,
  workspace,
}: WorkbenchContext): Destination | undefined {
  return sessionId && workspace
    ? {
        targetSessionId: sessionId,
        projectId: project?.id,
        workspaceId: workspace.workspaceId,
        workspace: workspace.hostPath,
      }
    : undefined;
}

async function readSessionTitle(
  { runtime, track }: WorkbenchContext,
  sessionId: string,
  signal: AbortSignal,
) {
  try {
    const { card } = await track(() =>
      runtime.sessions.get(asSessionId(sessionId), signal),
    );
    return card.session.title;
  } catch (error) {
    if (isDeleted(error)) return null;
    throw error;
  }
}

export function useFileWatch(context: WorkbenchContext, t: Translate) {
  const operations = useMemo(() => {
    if (!context.binding)
      throw new Error("File watch requires its own contribution");
    const { installationId: reference } = context.binding;
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      { scope: "installation", reference },
    );
  }, [context]);
  const [task, setTask] = useState<Task>();
  const [problem, setProblem] = useContextState<Problem>(context);
  const [said, setSaid] = useContextState<string>(context);
  const [checking, setChecking] = useState(false);
  useSyncExternalStore(
    operations.subscribeCommands,
    operations.commandsVersion,
  );
  const [command] = context.signal.aborted
    ? []
    : operations.commands(METHODS.configure);
  const unconfirmed = command?.state === "recoverable" ? command : undefined;
  const unanswered = unconfirmed !== undefined || checking;

  const reading = useRuntimeSnapshot<FileWatchRead>(
    context,
    [contributionTopic(context)],
    async (signal) => {
      const [settings, status, observations] = await Promise.all([
        operations.query(METHODS.get, {}, signal),
        operations.query(METHODS.status, {}, signal),
        operations.query(METHODS.events, {}, signal),
      ]);
      const target = settings.trigger?.targetSessionId;
      const session =
        target && target !== context.sessionId
          ? await readSessionTitle(context, target, signal)
          : undefined;
      return { settings, status, observations, session };
    },
  );

  const adopt = (settings: Settings) =>
    reading.adopt((current) =>
      current &&
      compareJSONNumbers(current.settings.revision, settings.revision) < 0
        ? { ...current, settings }
        : current,
    );

  async function updateEditor() {
    const latest = await operations.query(METHODS.get, {});
    if (context.signal.aborted || task?.kind !== "edit") return;
    adopt(latest);
    setTask((current) =>
      current === task ? { ...task, revision: latest.revision } : current,
    );
    setProblem({ text: t("conflict.edit") });
  }

  async function send(execute: () => Promise<Settings>) {
    if (!unconfirmed) setProblem(undefined);
    setSaid(undefined);
    try {
      const settings = await execute();
      if (context.signal.aborted) return;
      if (unconfirmed) reading.reload();
      else adopt(settings);
      setTask(undefined);
      setSaid(t(settings.trigger ? "said.saved" : "said.stopped"));
    } catch (error) {
      if (mutationSettlementIsUnknown(error)) {
        setProblem({ lookupError: error });
        return;
      }
      if (
        error instanceof OperationFailure &&
        error.code === REVISION_CONFLICT
      ) {
        if (task?.kind === "edit")
          await updateEditor().catch((cause) =>
            setProblem({ text: failureText(cause, t) }),
          );
        else {
          setProblem({ text: t("conflict.rule"), conflict: true });
          reading.reload();
        }
        return;
      }
      setProblem({ text: failureText(error, t) });
    }
  }

  return {
    operations,
    reading,
    task,
    problem: problem?.text,
    conflict: problem?.conflict,
    lookupError: problem?.lookupError,
    said,
    /** No other command can be sent yet. */
    busy: command !== undefined || checking,
    running: command?.state === "active" && !checking,
    /** The last command's result is unknown; it has to be checked before the next. */
    unanswered,
    checking,
    begin(next: Task) {
      setProblem(undefined);
      setTask(next);
    },
    cancel() {
      if (!unconfirmed) setProblem(undefined);
      setTask(undefined);
    },
    configure: (expectedRevision: Settings["revision"], trigger?: Trigger) =>
      void send(() =>
        operations.command(METHODS.configure, { expectedRevision, trigger }),
      ),
    async check() {
      if (!unconfirmed || checking) return;
      setChecking(true);
      await send(() => unconfirmed.recover());
      setChecking(false);
    },
  };
}

export type FileWatchState = ReturnType<typeof useFileWatch>;

export type WatchedRun = Pick<Run, "status" | "outcome">;

/** What became of the observations' Runs, by ID; null once a Run is deleted. */
export function useRuns(
  context: WorkbenchContext,
  observations: readonly Observation[],
) {
  return useRuntimeSnapshot<ReadonlyMap<string, WatchedRun | null>>(
    context,
    [{ name: "runs" }],
    async (signal, known) => {
      // A finished Run stays as it is, so only the others are read again.
      const unsettled = observations.flatMap(({ observedAt, destination }) => {
        if (!destination) return [];
        const run = known?.get(destination.runId);
        return run === null || run?.status === "finished"
          ? []
          : [{ ...destination, observedAt }];
      });
      const sessions = Map.groupBy(unsettled, ({ sessionId }) => sessionId);
      const found = await Promise.all(
        [...sessions].map(([sessionId, wanted]) =>
          readRuns(context, sessionId, wanted, signal),
        ),
      );
      return new Map([...(known ?? []), ...found.flat()]);
    },
    observations.map(({ id }) => id).join(" "),
  );
}

// A Session lists its newest Runs first and an observation's Run starts
// after it, so the read ends at the oldest observation.
async function readRuns(
  { runtime, track }: WorkbenchContext,
  sessionId: string,
  wanted: readonly { runId: string; observedAt: string }[],
  signal: AbortSignal,
): Promise<[string, WatchedRun | null][]> {
  const runs = new Map<string, WatchedRun | null>(
    wanted.map(({ runId }) => [runId, null]),
  );
  const since = Math.min(
    ...wanted.map(({ observedAt }) => Date.parse(observedAt)),
  );
  let left = runs.size;
  try {
    await track(() =>
      runtime.runs
        .list({ sessionId: asSessionId(sessionId) }, signal)
        .autoPagingEach(({ id, createdAt, status, outcome }) => {
          if (runs.get(id) === null) {
            runs.set(id, { status, outcome });
            left -= 1;
          }
          return left > 0 && Date.parse(createdAt) >= since;
        }),
    );
  } catch (error) {
    if (!isDeleted(error)) throw error;
  }
  return [...runs];
}
