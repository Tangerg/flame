import { RpcError, RpcStreamError } from "@flame/runtime-client";

import {
  ASYNC_OWNERSHIP_RETIRED as ABORTED,
  disposeAsyncIterable,
  drainUntilAbort,
  settleBeforeDeadline,
} from "@/lib/asyncOwnership";
import { delayUntilAborted } from "@/lib/abortableDelay";
import { cappedExponentialBackoffMs } from "@/lib/backoff";
import { type WorkspaceInvalidationEvent } from "@/features/workspace/domain/eventInvalidation";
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
  subscribeReads(
    target: readonly WorkspaceReadTarget[],
    signal: AbortSignal,
  ): Promise<AsyncIterable<WorkspaceInvalidationEvent> | undefined>;
  handleEvent(ev: WorkspaceInvalidationEvent): void;
  invalidateAll(): void;
  reportDisconnect(connectionGeneration: RuntimeConnectionGeneration, error?: unknown): void;
  reportWatchFailure(error: unknown): void;
}

export interface WorkspaceEventLoop {
  start(signal: AbortSignal, connectionGeneration: RuntimeConnectionGeneration): Promise<void>;
  retarget(target: readonly WorkspaceReadTarget[]): void;
}

export interface WorkspaceReadTarget {
  workspaceId: string;
  paths: readonly string[];
}

export function createWorkspaceEventLoop(deps: WorkspaceEventLoopDeps): WorkspaceEventLoop {
  let watchTarget: readonly WorkspaceReadTarget[] = [];
  let retireWatch: (() => void) | null = null;
  let generationLease: object = {};

  return {
    start(signal, connectionGeneration) {
      const ownGeneration = (generationLease = {});
      const receive = (event: WorkspaceInvalidationEvent) => {
        if (signal.aborted) return false;
        deps.handleEvent(event);
        return true;
      };
      return Promise.all([
        observeRuntime(deps, signal, connectionGeneration, receive),
        observeWatchTargets(deps, signal, {
          target: () => watchTarget,
          onRetarget(retire) {
            if (generationLease === ownGeneration) retireWatch = retire;
          },
          receive,
        }),
      ]).then(() => {
        if (generationLease === ownGeneration) retireWatch = null;
      });
    },
    retarget(target) {
      if (JSON.stringify(target) === JSON.stringify(watchTarget)) return;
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
    const events = await settleOpening(deps.subscribeRuntime, signal);
    if (events === ABORTED) return;
    if (!signal.aborted) deps.invalidateAll();
    await drainUntilAbort(events, signal, receive);
  } catch (error) {
    failure = error;
  }
  if (!signal.aborted) deps.reportDisconnect(connectionGeneration, failure);
}

interface WatchTargetPorts {
  target(): readonly WorkspaceReadTarget[];
  onRetarget(retire: () => void): void;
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
  target: readonly WorkspaceReadTarget[],
  signal: AbortSignal,
  { receive }: Pick<WatchTargetPorts, "receive">,
): Promise<void> {
  for (let failureIndex = 0; !signal.aborted; failureIndex += 1) {
    let delay = cappedExponentialBackoffMs(failureIndex, WATCH_RETRY_BASE_MS, WATCH_RETRY_CAP_MS);
    try {
      const events = await settleOpening(
        (attemptSignal) => deps.subscribeReads(target, attemptSignal),
        signal,
      );
      if (events === ABORTED || events === undefined) return;
      if (!signal.aborted)
        receive({
          topics: ["workspace"],
          workspaceIds: target.map((read) => read.workspaceId),
        });
      await drainUntilAbort(events, signal, receive);
      if (!signal.aborted) deps.reportWatchFailure(new Error("workspace file observation ended"));
    } catch (error) {
      if (signal.aborted) return;
      deps.reportWatchFailure(error);
      if (error instanceof RpcStreamError && !error.reconnect) return;
      if (error instanceof RpcError) {
        if (error.data.recovery !== "wait") return;
        delay = Math.max(delay, error.data.retryAfterMs ?? 0);
      }
    }
    await delayUntilAborted(delay, signal);
  }
}

function settleOpening<T extends AsyncIterable<WorkspaceInvalidationEvent> | undefined>(
  open: (signal: AbortSignal) => Promise<T>,
  lifetime: AbortSignal,
): Promise<T | typeof ABORTED> {
  return settleBeforeDeadline(
    lifetime,
    EVENT_OPENING_TIMEOUT_MS,
    new WorkspaceEventOpeningTimeoutError(),
    open,
    (late) => {
      if (late) void disposeAsyncIterable(late);
    },
  );
}
