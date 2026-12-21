import type { FlameClient } from "@flame/runtime-client";
import { composeAgent } from "@/features/agent/adapters/agent";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import { createComposer } from "@/features/composer/adapters/composerStatePorts";
import { NotificationFeed } from "@/features/notifications/public/notifications";
import { createMemoryNavigator } from "@/test/memoryNavigator";

import { invalidateWorkspaceEvent } from "@/features/workspace/adapters/queryInvalidation";
import { subscribeRuntimeWorkspaceEvents } from "@/features/workspace/adapters/runtimeWorkspaceEvents";
import type { TopicName } from "@flame/runtime-client/wire";

import { onTestFinished } from "vitest";
import { within } from "./observation";

export function openWebSession(
  client: FlameClient,
  sessionId: string,
  present: ConstructorParameters<typeof NotificationFeed>[0] = () => {},
) {
  const connection = createRuntimeConnectionProjection();
  const notifications = new NotificationFeed(present);
  const agent = composeAgent(
    () => client,
    createMemoryNavigator({ session: sessionId }),
    connection.stream,
    connection.scope,
    notifications,
  );
  if (sessionId) {
    agent.sessions.store.getState().rememberSelection(sessionId);
    agent.projection.store.getState().ensureSession(sessionId);
  }
  return {
    agent,
    connection,
    notifications,
    dispose() {
      agent.dispose();
      notifications.dispose();
      connection.dispose();
    },
  };
}

export function openWebComposer(
  { agent, connection }: ReturnType<typeof openWebSession>,
  sessionId: string,
) {
  const access = agent.access;
  const composer = createComposer(
    {
      getLifecycleSnapshot: access.getAgentSessionLifecycleSnapshot,
      subscribeLifecycle: access.subscribeAgentSessionLifecycle,
      subscribeDeleted: access.subscribeDeletedAgentSession,
    },
    connection.stream,
  );
  composer.store.getState().loadSession(sessionId);
  return composer;
}

export async function observeWebCatalog(
  client: FlameClient,
  web: ReturnType<typeof openWebSession>,
) {
  const stop = new AbortController();
  const changes = await subscribeRuntimeWorkspaceEvents(() => client, [], stop.signal);
  const events = changes[Symbol.asyncIterator]();
  onTestFinished(async () => {
    stop.abort();
    await events.return?.();
  });
  async function advance(...topics: TopicName[]) {
    const pending = new Set(topics);
    while (pending.size) {
      const { value, done } = await within(
        events.next(),
        "catalog refresh of " + [...pending].join(", "),
      );
      if (done) throw new Error("catalog ended before the change");
      invalidateWorkspaceEvent(web.agent.access, value);
      for (const topic of value.topics) pending.delete(topic);
    }
  }
  return advance;
}
