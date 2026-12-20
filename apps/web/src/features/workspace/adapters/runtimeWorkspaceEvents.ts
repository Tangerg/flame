import { type RuntimeAccess } from "@/features/connection/public/runtime";
import { RUNTIME_WATCH_METHOD, type CatalogEvent, type FlameClient } from "@flame/runtime-client";

import {
  runtimeCapability,
  runtimeSupportsStreamingMethod,
} from "@/features/connection/public/capabilities";
import { type WorkspaceReadTarget } from "@/features/workspace/application/workspaceEventLoop";
import {
  type WorkspaceInvalidationEvent,
  workspaceCatalogTopics,
} from "@/features/workspace/domain/eventInvalidation";
export function canSubscribeWorkspaceEvents(runtimeAccess: RuntimeAccess): boolean {
  return runtimeSupportsStreamingMethod(runtimeAccess, RUNTIME_WATCH_METHOD);
}

async function* invalidations(
  events: AsyncIterable<CatalogEvent>,
): AsyncIterable<WorkspaceInvalidationEvent> {
  for await (const event of events) {
    const changed = event.invalidate;
    const scopes = changed ? [changed.topic] : event.resync.topics;
    const sessionId = changed?.ref?.type === "Session" ? changed.ref.id : changed?.topic.sessionId;
    yield {
      topics: scopes.map((scope) => scope.name),
      workspaceIds: scopes.flatMap((scope) =>
        scope.name === "workspace" && scope.workspaceId ? [scope.workspaceId] : [],
      ),
      paths: changed?.changedPaths,
      sessionIds: sessionId ? [sessionId] : undefined,
    };
  }
}

export async function subscribeRuntimeWorkspaceEvents(
  runtimeClient: () => FlameClient,
  signal: AbortSignal,
): Promise<AsyncIterable<WorkspaceInvalidationEvent>> {
  const topics = workspaceCatalogTopics.map((name) => ({ name }));
  const { events } = await runtimeClient().runtime.watch({ topics }, signal);
  return invalidations(events);
}

export async function subscribeRuntimeWorkspaceReads(
  runtimeAccess: RuntimeAccess,
  runtimeClient: () => FlameClient,
  reads: readonly WorkspaceReadTarget[],
  signal: AbortSignal,
): Promise<AsyncIterable<WorkspaceInvalidationEvent> | undefined> {
  if (!reads.length || !runtimeCapability(runtimeAccess, "fileWatch")) return;
  const topics = reads.map(({ workspaceId, paths }) => ({
    name: "workspace" as const,
    workspaceId,
    ...(paths.length ? { paths: [...paths] } : {}),
  }));
  const { events } = await runtimeClient().runtime.watch({ topics }, signal);
  return invalidations(events);
}
