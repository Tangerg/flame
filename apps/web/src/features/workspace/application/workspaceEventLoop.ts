import {
  ASYNC_OWNERSHIP_RETIRED as ABORTED,
  disposeAsyncIterable,
  drainUntilAbort,
  settleBeforeAbort,
} from "@/lib/asyncOwnership";
import { delayUntilAborted } from "@/lib/abortableDelay";
import { cappedExponentialBackoffMs } from "@/lib/backoff";
import {
  type WorkspaceInvalidationEvent,
  type WorkspaceWatchScope,
} from "@/features/workspace/domain/eventInvalidation";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
const EVENT_OPENING_TIMEOUT_MS = 10_000;
const WATCH_RETRY_BASE_MS = 1_000;
const WATCH_RETRY_CAP_MS = 30_000;

class WorkspaceEventOpeningTimeoutError extends Error {
  override readonly name = "WorkspaceEventOpeningTimeoutError";

  constructor() {
    super("runtime_event_subscription_opening_timeout");
  }
}

interface WorkspaceEventLoopDeps {
  subscribeRuntime(signal: AbortSignal): Promise<AsyncIterable<WorkspaceInvalidationEvent>>;
  resolveWatch(
    target: WorkspaceWatchTarget,
    signal: AbortSignal,
  ): Promise<WorkspaceFileWatch | undefined>;
  handleEvent(ev: WorkspaceInvalidationEvent): void;
  invalidateAll(): void;
  reportDisconnect(connectionGeneration: RuntimeConnectionGeneration, error?: unknown): void;
  reportWatchFailure(error: unknown): void;
  openingTimeoutMs?: number;
}

export interface WorkspaceFileWatch {
  scopes: readonly WorkspaceWatchScope[];
  subscribe(signal: AbortSignal): Promise<AsyncIterable<WorkspaceInvalidationEvent>>;
}

export interface WorkspaceEventLoop {
  start(signal: AbortSignal, connectionGeneration: RuntimeConnectionGeneration): Promise<void>;
  retarget(target: WorkspaceWatchTarget): void;
}

export interface WorkspaceReadTarget {
  cwd?: string;
  paths: readonly string[];
}

export type WorkspaceWatchTarget = ({ type: "none" } | { type: "workspace"; cwd?: string }) & {
  reads?: readonly WorkspaceReadTarget[];
};

function sameTarget(left: WorkspaceWatchTarget, right: WorkspaceWatchTarget): boolean {
  return (
    left.type === right.type &&
    JSON.stringify(left.reads ?? []) === JSON.stringify(right.reads ?? []) &&
    (left.type === "none" || right.type === "none" || left.cwd === right.cwd)
  );
}

export function createWorkspaceEventLoop(deps: WorkspaceEventLoopDeps): WorkspaceEventLoop {
  let watchTarget: WorkspaceWatchTarget = { type: "none" };
  let retireWatch: (() => void) | null = null;
  let generationLease: object = {};

  return {
    start(signal, connectionGeneration) {
      const ownGeneration = (generationLease = {});
      let scopes: readonly WorkspaceWatchScope[] = [];
      const receive = (event: WorkspaceInvalidationEvent) => {
        if (signal.aborted) return false;
        deps.handleEvent(scopes.length ? { ...event, watchScopes: scopes } : event);
        return true;
      };
      return Promise.all([
        observeRuntime(deps, signal, connectionGeneration, receive),
        observeWatchTargets(deps, signal, {
          target: () => watchTarget,
          onRetarget(retire) {
            if (generationLease === ownGeneration) retireWatch = retire;
          },
          publishScopes(next) {
            scopes = next;
          },
          receive,
        }),
      ]).then(() => {
        if (generationLease === ownGeneration) retireWatch = null;
      });
    },
    retarget(target) {
      if (sameTarget(target, watchTarget)) return;
      watchTarget = target;
      retireWatch?.();
    },
  };
}

async function observeRuntime(
  deps: WorkspaceEventLoopDeps,
  signal: AbortSignal,
  connectionGeneration: RuntimeConnectionGeneration,
  receive: (event: WorkspaceInvalidationEvent) => boolean,
): Promise<void> {
  if (signal.aborted) return;
  let failure: unknown;
  try {
    const events = await settleOpening(deps.subscribeRuntime, signal, deps.openingTimeoutMs);
    if (events === ABORTED) return;
    if (!signal.aborted) deps.invalidateAll();
    await drainUntilAbort(events, signal, receive);
  } catch (error) {
    failure = error;
  }
  if (!signal.aborted) deps.reportDisconnect(connectionGeneration, failure);
}

interface WatchTargetPorts {
  target(): WorkspaceWatchTarget;
  onRetarget(retire: () => void): void;
  publishScopes(scopes: readonly WorkspaceWatchScope[]): void;
  receive(event: WorkspaceInvalidationEvent): boolean;
}

async function observeWatchTargets(
  deps: WorkspaceEventLoopDeps,
  signal: AbortSignal,
  ports: WatchTargetPorts,
): Promise<void> {
  while (!signal.aborted) {
    const scope = new AbortController();
    ports.onRetarget(() => {
      ports.publishScopes([]);
      scope.abort();
    });
    const scopeSignal = AbortSignal.any([signal, scope.signal]);
    await observeFileWatch(deps, ports.target(), scopeSignal, ports);
    if (!scopeSignal.aborted) {
      // An unwatchable scope needs a new target before it can open a stream.
      await new Promise<void>((resolve) =>
        scopeSignal.addEventListener("abort", () => resolve(), { once: true }),
      );
    }
  }
}

async function observeFileWatch(
  deps: WorkspaceEventLoopDeps,
  target: WorkspaceWatchTarget,
  signal: AbortSignal,
  { publishScopes, receive }: Pick<WatchTargetPorts, "publishScopes" | "receive">,
): Promise<void> {
  for (let failureIndex = 0; !signal.aborted; failureIndex += 1) {
    try {
      let scopes: readonly WorkspaceWatchScope[] = [];
      const events = await settleOpening(
        async (attemptSignal) => {
          const watch = await deps.resolveWatch(target, attemptSignal);
          attemptSignal.throwIfAborted();
          scopes = watch?.scopes ?? [];
          publishScopes(scopes);
          return watch?.subscribe(attemptSignal);
        },
        signal,
        deps.openingTimeoutMs,
      );
      if (events === ABORTED || events === undefined) return;
      if (!signal.aborted)
        receive({
          type: "resync",
          topics: ["files.changed"],
          watchIds: scopes.map((scope) => scope.watchId),
        });
      await drainUntilAbort(events, signal, (event) => {
        if (signal.aborted) return false;
        // The no-watch stream already delivers direct file changes. A resync may
        // also cover missed watch updates even when it does not name watch IDs.
        if (event.type === "resync" || (event.type === "files.changed" && event.watchId))
          return receive(event);
        return true;
      });
      if (!signal.aborted) deps.reportWatchFailure(new Error("workspace file observation ended"));
    } catch (error) {
      if (!signal.aborted) deps.reportWatchFailure(error);
    }
    await delayUntilAborted(
      cappedExponentialBackoffMs(failureIndex, WATCH_RETRY_BASE_MS, WATCH_RETRY_CAP_MS),
      signal,
    );
  }
}

function settleOpening<T extends AsyncIterable<WorkspaceInvalidationEvent> | undefined>(
  open: (signal: AbortSignal) => Promise<T>,
  lifetime: AbortSignal,
  timeoutMs = EVENT_OPENING_TIMEOUT_MS,
): Promise<T | typeof ABORTED> {
  const controller = new AbortController();
  const signal = AbortSignal.any([lifetime, controller.signal]);
  const operation = open(signal);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let deadlineSettled = false;
  let releaseDeadline!: () => void;
  const deadline = new Promise<never>((_resolve, reject) => {
    releaseDeadline = () => {
      if (deadlineSettled) return;
      deadlineSettled = true;
      reject();
    };
    timer = setTimeout(() => {
      timer = undefined;
      deadlineSettled = true;
      const error = new WorkspaceEventOpeningTimeoutError();
      reject(error);
      controller.abort(error);
    }, timeoutMs);
  });
  return Promise.race([
    settleBeforeAbort(operation, signal, (late) => {
      if (late) void disposeAsyncIterable(late);
    }),
    deadline,
  ]).finally(() => {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
    releaseDeadline();
  });
}
