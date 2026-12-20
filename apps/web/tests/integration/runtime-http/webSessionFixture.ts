import type { FlameClient } from "@flame/runtime-client";
import { composeAgent } from "@/features/agent/adapters/agent";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import { createComposer } from "@/features/composer/adapters/composerStatePorts";
import { NotificationFeed } from "@/features/notifications/public/notifications";
import { createMemoryNavigator } from "@/test/memoryNavigator";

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
