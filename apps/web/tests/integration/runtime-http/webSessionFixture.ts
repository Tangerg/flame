import { createSidecarClient, type FlameClient } from "@flame/runtime-client";
import { composeAgent } from "@/features/agent/adapters/agent";
import { bindAgentSession } from "@/features/agent/adapters/agentSessionBinding";
import { registerAgentDataProviders } from "@/features/agent/adapters/runtimeDataProviders";
import { submitAgentInput } from "@/features/agent/application/input/submitAgentInput";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import { runtimeServiceInspector } from "@/features/connection/adapters/runtimeServiceInspector";
import { createComposer } from "@/features/composer/adapters/composerStatePorts";
import { submitComposer } from "@/features/composer/application/submitComposer";
import type { WorkingDirectoryAccess } from "@/features/navigation/public/workingDirectory";
import { DraftContent } from "@/features/composer/domain/draft";
import type { Message } from "@/features/agent/public/sessionView";
import {
  messageDraftContent,
  resendEditedMessage,
} from "@/features/chat/message-actions/public/messageActions";
import { NotificationFeed } from "@/features/notifications/public/notifications";
import type { RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { registerProjectDataProviders } from "@/features/projects/adapters/runtimeProjects";
import { registerProviderDataProviders } from "@/features/providers/adapters/runtimeDataProviders";
import { registerShellDataProviders } from "@/features/shells/adapters/runtimeShells";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { definePlugin } from "@/extensions/definePlugin";
import { createMemoryNavigator } from "@/test/memoryNavigator";

import { refreshWorkspaceReadModels } from "@/features/workspace/adapters/queryInvalidation";
import { registerWorkspaceDataProviders } from "@/features/workspace/adapters/runtimeDataProviders";
import { subscribeRuntimeWorkspaceEvents } from "@/features/workspace/adapters/runtimeWorkspaceEvents";
import type { TopicName } from "@flame/runtime-client/wire";

import { onTestFinished } from "vitest";
import { within } from "./observation";

/** Delay the old watch without holding responses to other HTTP requests. */
export function holdSessionChanges(response: Response, until: () => Promise<void> | undefined) {
  if (!response.body) throw new Error("missing Session watch stream");
  const delayed = new TransformStream<Uint8Array, Uint8Array>({
    async transform(chunk, controller) {
      const wait = until();
      if (wait) await wait;
      controller.enqueue(chunk);
    },
  });
  return new Response(response.body.pipeThrough(delayed), {
    headers: response.headers,
    status: response.status,
  });
}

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
  onTestFinished(() => localStorage.clear());
  const web = openWebSession(client, sessionId, present);
  const sidecar = createSidecarClient({ baseUrl });
  web.connection.start(runtimeServiceInspector({ endpoint: baseUrl, client, sidecar }));
  web.agent.start();
  await web.connection.status.refresh();
  const composer = openWebComposer(web, sessionId);
  const stops = [composer.start(), followWebSession(web, client)];
  return {
    ...web,
    composer,
    dispose() {
      for (const stop of stops) {
        stop();
      }
      composer.dispose();
      web.dispose();
    },
  };
}

/**
 * Observes the Session on the page, or the one being prepared behind a draft, on each connection as
 * the app does.
 */
function followWebSession(
  { agent, connection: { stream } }: ReturnType<typeof openWebSession>,
  client: FlameClient,
) {
  const { sessions, access } = agent;
  let observed = "";
  let connected: RuntimeConnectionGeneration | null = null;
  let unbind = () => {};
  const follow = () => {
    const next = sessions.store.getState().draftOpening?.sessionId ?? access.getActiveSessionId();
    const generation = stream.connectionGeneration();
    if (next === observed && generation === connected) return;
    unbind();
    observed = next;
    connected = generation;
    unbind =
      next && generation
        ? bindAgentSession(
            agent.sessionDependencies(),
            () => client,
            next,
            () => stream.reportConnectionLoss(generation),
          )
        : () => {};
  };
  const stops = [
    sessions.store.subscribe(follow),
    access.subscribeActiveSessionId(follow),
    stream.subscribeConnection(follow),
  ];
  follow();
  return () => {
    for (const stop of stops) {
      stop();
    }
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
    readiness: () => "ready",
  });
}

/** Opens a sent message, gives it another text and sends it again, as its editor does. */
export async function resendWebMessage(
  { agent, notifications }: ReturnType<typeof openWebSession>,
  { access }: ReturnType<typeof openWebComposer>,
  message: Message,
  text: string,
) {
  const { messageDrafts } = access;
  messageDrafts.begin(agent.access.getActiveSessionId(), message.id, messageDraftContent(message));
  const draft = messageDrafts.change(message.id, (current) =>
    current.withContent(DraftContent.fromText(text)),
  );
  if (!draft) throw new Error("the message is not open for changes");
  await resendEditedMessage(notifications, agent.access, access, message, {
    draft,
    restoresFiles: false,
  });
}

/** Lets the reads of the app go through this client. */
export async function provideWebReads(
  client: FlameClient,
  { connection }: Pick<ReturnType<typeof openWebSession>, "connection">,
) {
  const kernel = await startKernel([
    definePlugin({
      name: "flame.test.web-reads",
      setup({ contributions }) {
        const runtimeClient = () => client;
        registerAgentDataProviders(
          contributions,
          runtimeClient,
          connection.stream.connectionGeneration,
        );
        registerProjectDataProviders(contributions, runtimeClient);
        registerProviderDataProviders(contributions, runtimeClient);
        registerShellDataProviders(contributions, runtimeClient);
        registerWorkspaceDataProviders(contributions, runtimeClient);
      },
    }),
  ]);
  onTestFinished(() => stopKernel(kernel));
}

/** The app's reads and the changes that keep them current. */
export async function observeWebCatalog(
  client: FlameClient,
  web: ReturnType<typeof openWebSession>,
) {
  await provideWebReads(client, web);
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
      refreshWorkspaceReadModels(web.agent.access, value);
      for (const topic of value.topics) {
        pending.delete(topic);
      }
    }
  }
  return advance;
}
