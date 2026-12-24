import {
  useEffect,
  useEffectEvent,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react";
import {
  bindOperations,
  contributionTopic,
  failureText,
  observeRuntimeSnapshot,
  OperationFailure,
  useContextState,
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

/** Where a rule's work goes: on with one conversation, or a new one each time. */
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
  /** The title of the rule's conversation when it is not this one; null once deleted. */
  conversation?: string | null;
}

/** What a dialog is about, and the revision its command replaces. */
export type Task = { revision: Settings["revision"] } & (
  | { kind: "edit"; rule?: Trigger; destinations: readonly Destination[] }
  | { kind: "stop"; title: string }
);

const REVISION_CONFLICT = "revision_conflict";

function isDeleted(error: unknown) {
  return error instanceof RpcError && error.data.code === "not_found";
}

/** The conversation the person is in, as a rule's destination. */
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

// Reads once the subscription is live and after each change; a newer read retires
// the one it overtakes. No later read restores a lost subscription, so that
// failure stays until the view starts over.
function useObservedRead(
  context: WorkbenchContext,
  topic: "contribution" | "runs",
  subject: string,
  read: (signal: AbortSignal) => Promise<void>,
) {
  const [failure, setFailure] = useContextState<{
    read?: string;
    live?: string;
  }>(context);
  const [attempt, setAttempt] = useState(0);
  const latest = useEffectEvent(read);
  useEffect(() => {
    if (!subject) return;
    let reader: AbortController | undefined;
    setFailure(undefined);
    return observeRuntimeSnapshot(
      context,
      {
        topics: [
          topic === "contribution"
            ? contributionTopic(context)
            : { name: topic },
        ],
      },
      (signal) => {
        reader?.abort();
        reader = new AbortController();
        const reading = AbortSignal.any([signal, reader.signal]);
        const settle = (read?: string) => {
          if (!reading.aborted)
            setFailure((current) => ({ live: current?.live, read }));
        };
        latest(reading).then(
          () => settle(),
          (error) => settle(failureText(error)),
        );
      },
      (error) =>
        setFailure((current) => ({ ...current, live: failureText(error) })),
    );
  }, [context, topic, subject, attempt, setFailure]);
  return {
    error: failure?.read ?? failure?.live,
    reload: () => setAttempt((current) => current + 1),
  };
}

async function readConversation(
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
  const [read, setRead] = useContextState<FileWatchRead>(context);
  const [task, setTask] = useState<Task>();
  const [problem, setProblem] = useContextState<string>(context);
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

  const { error: readError, reload } = useObservedRead(
    context,
    "contribution",
    "rule",
    async (signal) => {
      const [settings, status, observations] = await Promise.all([
        operations.query(METHODS.get, {}, signal),
        operations.query(METHODS.status, {}, signal),
        operations.query(METHODS.events, {}, signal),
      ]);
      const target = settings.trigger?.targetSessionId;
      const conversation =
        target && target !== context.sessionId
          ? await readConversation(context, target, signal)
          : undefined;
      if (!signal.aborted)
        setRead({ settings, status, observations, conversation });
    },
  );

  const adopt = (settings: Settings) =>
    setRead((current) => current && { ...current, settings });

  // The dialog keeps what was typed and moves to the rule it conflicted with, so
  // confirming it again is a decision about that rule.
  async function adoptLatest() {
    const latest = await operations.query(METHODS.get, {});
    adopt(latest);
    setTask((current) => current && { ...current, revision: latest.revision });
    setProblem(t(`conflict.${task?.kind ?? "rule"}`));
  }

  async function send(execute: () => Promise<Settings>) {
    setProblem(undefined);
    setSaid(undefined);
    try {
      const settings = await execute();
      if (context.signal.aborted) return;
      adopt(settings);
      setTask(undefined);
      setSaid(t(settings.trigger ? "said.saved" : "said.stopped"));
    } catch (error) {
      setProblem(failureText(error));
      if (error instanceof OperationFailure && error.code === REVISION_CONFLICT)
        await adoptLatest().catch((cause) => setProblem(failureText(cause)));
    }
  }

  return {
    operations,
    read,
    readError,
    reload,
    task,
    problem,
    said,
    /** No other command can be sent yet. */
    busy: command !== undefined,
    running: command?.state === "active",
    /** The last command's result is unknown; it has to be checked before the next. */
    unanswered: unconfirmed !== undefined || checking,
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
      if (!unconfirmed) return;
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
  const [runs, setRuns] =
    useContextState<ReadonlyMap<string, WatchedRun | null>>(context);
  // A finished Run stays as it is, so only the others are read again.
  const unsettled = observations.flatMap(({ observedAt, destination }) => {
    if (!destination) return [];
    const run = runs?.get(destination.runId);
    return run === null || run?.status === "finished"
      ? []
      : [{ ...destination, observedAt }];
  });
  const observed = useObservedRead(
    context,
    "runs",
    unsettled.map(({ runId }) => runId).join(" "),
    async (signal) => {
      const sessions = Map.groupBy(unsettled, ({ sessionId }) => sessionId);
      const found = await Promise.all(
        [...sessions].map(([sessionId, wanted]) =>
          readRuns(context, sessionId, wanted, signal),
        ),
      );
      if (!signal.aborted)
        setRuns((current) => new Map([...(current ?? []), ...found.flat()]));
    },
  );
  return { runs, ...observed };
}

// A conversation lists its newest Runs first and an observation's Run starts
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
