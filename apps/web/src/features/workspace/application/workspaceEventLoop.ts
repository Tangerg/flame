import { RpcError, RpcStreamError } from "@flame/runtime-client";

import {
  ASYNC_OWNERSHIP_RETIRED as ABORTED,
  disposeAsyncIterable,
  drainUntilAbort,
  settleBeforeDeadline,
} from "@/lib/asyncOwnership";
import { delayUntilAborted } from "@/lib/abortableDelay";
import { cappedExponentialBackoffMs } from "@/lib/backoff";
import {
  workspaceCatalogTopics,
  type WorkspaceInvalidationEvent,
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
  subscribeRuntime(
    target: readonly WorkspaceReadTarget[],
    signal: AbortSignal,
  ): Promise<AsyncIterable<WorkspaceInvalidationEvent>>;
  handleEvent(ev: WorkspaceInvalidationEvent): void;
  invalidateAll(): void;
  openCatalogs(connectionGeneration: RuntimeConnectionGeneration): void;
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
  let target: readonly WorkspaceReadTarget[] = [];
  let retarget: (() => void) | undefined;

  return {
    async start(signal, generation) {
      if (signal.aborted) return;
      let live: AbortController | undefined;
      let opening: AbortController | undefined;
      const closed = Promise.withResolvers<void>();
      const close = () => {
        opening?.abort();
        live?.abort();
        closed.resolve();
      };
      signal.addEventListener("abort", close, { once: true });
      const receive = (event: WorkspaceInvalidationEvent) => {
        generation.process.announceCatalogs(event.topics);
        deps.handleEvent(event);
        return true;
      };
      // One Host subscription keeps short commands off the browser's queue
      // behind permanent HTTP/1 streams. Hand over only after the new catalog
      // is listening, so retargeting a file cannot lose an unrelated change.
      let failed: { reads: readonly WorkspaceReadTarget[]; error: RpcStreamError } | undefined;
      let streamFailures = 0;
      let opened = false;
      const observe = async (reads: readonly WorkspaceReadTarget[]) => {
        opening?.abort();
        const scope = new AbortController();
        opening = scope;
        const lifetime = scope.signal;
        if (reads.length && failed?.reads === reads) {
          if (!failed.error.reconnect) return;
          const delay = cappedExponentialBackoffMs(
            streamFailures++,
            WATCH_RETRY_BASE_MS,
            WATCH_RETRY_CAP_MS,
          );
          await delayUntilAborted(Math.max(delay, failed.error.data.retryAfterMs ?? 0), lifetime);
          if (lifetime.aborted) return;
        }
        if (reads.length) failed = undefined;
        for (let attempt = 0; !lifetime.aborted; attempt++) {
          try {
            const events = await settleBeforeDeadline(
              lifetime,
              EVENT_OPENING_TIMEOUT_MS,
              new WorkspaceEventOpeningTimeoutError(),
              (request) => deps.subscribeRuntime(reads, request),
              (late) => void disposeAsyncIterable(late),
            );
            if (events === ABORTED) return;
            if (lifetime.aborted) {
              await disposeAsyncIterable(events);
              return;
            }
            const previous = live;
            live = scope;
            opening = undefined;
            previous?.abort();
            if (!previous) {
              const everything = [...workspaceCatalogTopics, "workspace"] as const;
              if (opened) {
                // Close the catalog gap without replacing the connection or live Session watches.
                receive({ topics: everything });
              } else {
                opened = true;
                deps.invalidateAll();
                if (lifetime.aborted) return;
                generation.process.announceCatalogs(everything);
                deps.openCatalogs(generation);
              }
              if (target.length && !opening && !lifetime.aborted) void observe(target);
            }
            if (reads.length)
              receive({
                topics: ["workspace"],
                workspaceIds: reads.map((read) => read.workspaceId),
              });
            await drainUntilAbort(events, lifetime, (event) => {
              if (reads.length) streamFailures = 0;
              return receive(event);
            });
            if (!lifetime.aborted) throw new Error("Runtime catalog observation ended");
            return;
          } catch (error) {
            if (lifetime.aborted) return;
            if (
              live === scope &&
              reads.length &&
              error instanceof RpcStreamError &&
              error.data.code !== "unauthenticated" &&
              error.data.code !== "revision_mismatch"
            ) {
              // The alert applies to a combined stream. Re-establish the base
              // catalog first; an invalid file scope must wait for a new target.
              failed = { reads, error };
              live = undefined;
              scope.abort();
              deps.reportWatchFailure(error);
              if (!signal.aborted) void observe([]);
              return;
            }
            if (!live || live === scope) {
              deps.reportDisconnect(generation, error);
              close();
              return;
            }
            // Refusal of a new file scope cannot invalidate the live catalog.
            deps.reportWatchFailure(error);
            if (error instanceof RpcStreamError && !error.reconnect) return;
            if (error instanceof RpcError && error.data.recovery !== "wait") return;
            const delay = cappedExponentialBackoffMs(
              attempt,
              WATCH_RETRY_BASE_MS,
              WATCH_RETRY_CAP_MS,
            );
            await delayUntilAborted(
              error instanceof RpcError ? Math.max(delay, error.data.retryAfterMs ?? 0) : delay,
              lifetime,
            );
          }
        }
      };
      const update = () => {
        if (live && !signal.aborted) void observe(target);
      };
      retarget = update;
      void observe([]);
      await closed.promise;
      signal.removeEventListener("abort", close);
      if (retarget === update) retarget = undefined;
    },
    retarget(reads) {
      if (JSON.stringify(target) === JSON.stringify(reads)) return;
      target = reads;
      retarget?.();
    },
  };
}
