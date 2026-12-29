import { RpcError, RpcProtocolError, RpcStreamError } from "@flame/runtime-client";

import { ASYNC_OWNERSHIP_RETIRED as ABORTED, settleBeforeDeadline } from "@/lib/asyncOwnership";
import { delayUntilAborted } from "@/lib/abortableDelay";
import { cappedExponentialBackoffMs } from "@/lib/backoff";
import {
  workspaceCatalogTopics,
  type WorkspaceInvalidationEvent,
} from "@/features/workspace/domain/eventInvalidation";
import {
  followRuntime,
  type RuntimeConnectionGeneration,
  type RuntimeStream,
} from "@/features/connection/public/services";

const EVENT_OPENING_TIMEOUT_MS = 10_000;
const WATCH_RETRY_BASE_MS = 1_000;
const WATCH_RETRY_CAP_MS = 30_000;

function retryDelay(error: unknown, attempt: number): number | undefined {
  if (error instanceof RpcProtocolError) return;
  if (error instanceof RpcError) {
    const retry =
      error instanceof RpcStreamError ? error.reconnect : error.data.recovery === "wait";
    if (!retry) return;
  }
  const delay = cappedExponentialBackoffMs(attempt, WATCH_RETRY_BASE_MS, WATCH_RETRY_CAP_MS);
  return error instanceof RpcError ? Math.max(delay, error.data.retryAfterMs ?? 0) : delay;
}

interface WorkspaceEventSubscription {
  stream: RuntimeStream;
  subscribeReadTargets(update: (reads: readonly WorkspaceReadTarget[]) => void): () => void;
  retireReadModels(): void;
  subscribeRuntime(
    target: readonly WorkspaceReadTarget[],
    signal: AbortSignal,
  ): Promise<AsyncIterable<WorkspaceInvalidationEvent>>;
  handleEvent(ev: WorkspaceInvalidationEvent): void;
  invalidateAll(): void;
  reportWatchFailure(error: unknown): void;
}

export interface WorkspaceReadTarget {
  workspaceId: string;
  paths: readonly string[];
}

export function startWorkspaceEventSubscription(deps: WorkspaceEventSubscription): () => void {
  const { stream } = deps;
  const start = (generation: RuntimeConnectionGeneration | null) =>
    generation ? followCatalogs(deps, generation) : undefined;
  let close = start(stream.connectionGeneration());
  const unsubscribe = followRuntime(stream, stream.connectionGeneration, (generation) => {
    close?.();
    deps.retireReadModels();
    close = start(generation);
  });
  return () => {
    unsubscribe();
    close?.();
  };
}

function followCatalogs(deps: WorkspaceEventSubscription, generation: RuntimeConnectionGeneration) {
  let target: readonly WorkspaceReadTarget[] = [];
  let live: AbortController | undefined;
  let opening: AbortController | undefined;
  const receive = (event: WorkspaceInvalidationEvent) => {
    generation.process.announceCatalogs(event.topics);
    deps.handleEvent(event);
  };
  // One Host subscription keeps short commands off the browser's queue
  // behind permanent HTTP/1 streams. Hand over only after the new catalog
  // is listening, so retargeting a file cannot lose an unrelated change.
  let failed: RpcStreamError | undefined;
  let streamFailures = 0;
  const observe = async (reads: readonly WorkspaceReadTarget[]) => {
    opening?.abort();
    const scope = new AbortController();
    opening = scope;
    const lifetime = scope.signal;
    if (reads.length && failed) {
      const delay = retryDelay(failed, streamFailures++);
      if (delay === undefined) return;
      await delayUntilAborted(delay, lifetime);
      if (lifetime.aborted) return;
      failed = undefined;
    }
    for (let attempt = 0; !lifetime.aborted; attempt++) {
      try {
        const events = await settleBeforeDeadline(
          lifetime,
          EVENT_OPENING_TIMEOUT_MS,
          new Error("Timed out opening the Runtime catalog"),
          (request) => deps.subscribeRuntime(reads, request),
        );
        if (events === ABORTED || lifetime.aborted) return;
        const previous = live;
        live = scope;
        opening = undefined;
        previous?.abort();
        if (!previous) {
          const everything = [...workspaceCatalogTopics, "workspace"] as const;
          if (deps.stream.catalogGeneration() === generation) {
            // Close the catalog gap without replacing the connection or live Session watches.
            receive({ topics: everything });
          } else {
            deps.invalidateAll();
            if (lifetime.aborted) return;
            generation.process.announceCatalogs(everything);
            deps.stream.openCatalogs(generation);
          }
          if (target.length && !opening && !lifetime.aborted) void observe(target);
        }
        if (reads.length) {
          receive({
            topics: ["workspace"],
            workspaceIds: reads.map((read) => read.workspaceId),
          });
        }
        for await (const event of events) {
          if (lifetime.aborted) return;
          if (reads.length) streamFailures = 0;
          receive(event);
        }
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
          if (target === reads) failed = error;
          live = undefined;
          scope.abort();
          deps.reportWatchFailure(error);
          void observe([]);
          return;
        }
        if (!live || live === scope) {
          deps.stream.reportConnectionLoss(generation);
          return;
        }
        // Refusal of a new file scope cannot invalidate the live catalog.
        deps.reportWatchFailure(error);
        const delay = retryDelay(error, attempt);
        if (delay === undefined) return;
        await delayUntilAborted(delay, lifetime);
      }
    }
  };
  const unsubscribe = deps.subscribeReadTargets((reads) => {
    target = reads;
    failed = undefined;
    streamFailures = 0;
    if (live) void observe(target);
  });
  void observe([]);
  return () => {
    unsubscribe();
    opening?.abort();
    live?.abort();
  };
}
