import { type CatalogEvent, type FlameClient } from "@flame/runtime-client";

import { type WorkspaceReadTarget } from "@/features/workspace/application/workspaceEventLoop";
import {
  type WorkspaceInvalidationEvent,
  workspaceCatalogTopics,
} from "@/features/workspace/domain/eventInvalidation";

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
  reads: readonly WorkspaceReadTarget[],
  signal: AbortSignal,
): Promise<AsyncIterable<WorkspaceInvalidationEvent>> {
  const topics = [
    ...workspaceCatalogTopics.map((name) => ({ name })),
    { name: "plugins" as const },
    { name: "bindings" as const },
    ...reads.map(({ workspaceId, paths }) => ({
      name: "workspace" as const,
      workspaceId,
      ...(paths.length ? { paths: [...paths] } : {}),
    })),
  ];
  const { events } = await runtimeClient().runtime.watch({ topics }, signal);
  return invalidations(events);
}
