import { createSidecarClient, type FlameClient } from "@flame/runtime-client";
import { composeAgent } from "@/features/agent/adapters/agent";
import { bindAgentSession } from "@/features/agent/adapters/agentSessionBinding";
import { submitAgentInput } from "@/features/agent/application/input/submitAgentInput";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import { runtimeServiceInspector } from "@/features/connection/adapters/runtimeServiceInspector";
import { createComposer } from "@/features/composer/adapters/composerStatePorts";
import { submitComposer } from "@/features/composer/application/submitComposer";
import type { WorkingDirectoryAccess } from "@/features/navigation/public/workingDirectory";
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
      conversationKey: access.conversationKey,
    },
    connection.stream,
  );
  composer.store.getState().loadSession(sessionId);
  return composer;
}

/** A connected window: its composer and its observation follow the Session on the page. */
export async function openWebConversation(
  baseUrl: string,
  client: FlameClient,
  sessionId: string,
  present?: Parameters<typeof openWebSession>[2],
) {
  const web = openWebSession(client, sessionId, present);
  const sidecar = createSidecarClient({ baseUrl });
  web.connection.start(runtimeServiceInspector(() => ({ endpoint: baseUrl, client, sidecar })));
  await web.connection.status.refresh();
  const composer = openWebComposer(web, sessionId);
  const stops = [composer.start(), followWebSession(web, client)];
  return {
    ...web,
    composer,
    dispose() {
      for (const stop of stops) stop();
      composer.dispose();
      web.dispose();
    },
  };
}

/** Observes the Session on the page, or the one being prepared behind a draft, as the app does. */
export function followWebSession(
  { agent }: ReturnType<typeof openWebSession>,
  client: FlameClient,
) {
  const { sessions, access } = agent;
  let observed = "";
  let unbind = () => {};
  const follow = () => {
    const next = sessions.store.getState().draftOpening?.sessionId ?? access.getActiveSessionId();
    if (next === observed) return;
    unbind();
    observed = next;
    unbind = next
      ? bindAgentSession(
          agent.sessionDependencies(),
          () => client,
          next,
          () => {},
        )
      : () => {};
  };
  const stops = [sessions.store.subscribe(follow), access.subscribeActiveSessionId(follow)];
  follow();
  return () => {
    for (const stop of stops) stop();
    unbind();
  };
}

/** Sends what the composer holds, as its button does. Returning the focus needs a page. */
export function sendWebInput(
  { agent }: ReturnType<typeof openWebSession>,
  composer: ReturnType<typeof openWebComposer>,
  directory: Pick<WorkingDirectoryAccess, "choose"> = {
    choose: () => {
      throw new Error("a folder was asked for");
    },
  },
) {
  submitComposer({
    agent: agent.access,
    composer: { ...composer.access, captureFocus: () => () => {} },
    directory,
    sendInput: (id, input) => submitAgentInput(agent.dependencies, id, input),
    rejectsImages: false,
    canSend: () => true,
  });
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
