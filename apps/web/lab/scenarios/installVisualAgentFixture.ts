import type { VisualAgentState } from "./agentFixtureStates";
import { createElement } from "react";
import { type ComponentDefinition, type PluginComponent } from "@flame/component-sdk";
import { contributeLayout } from "@/extensions/contributeHelpers";
import {
  InstalledComposerStatus,
  RenderingComponent,
} from "@/features/plugins/ui/InstalledComponent";
import { InstalledTranscriptRail } from "@/features/plugins/ui/InstalledTranscriptRail";
import { InstalledTranscriptSearch } from "@/features/plugins/ui/InstalledTranscriptSearch";
import { InstalledGoalEditor } from "@/features/plugins/ui/InstalledGoalEditor";
import { InstalledMessageAction } from "@/features/plugins/ui/InstalledMessageAction";
import { visualComponentProps } from "./installedComponentProps";
import { VISUAL_FEEDBACK_BINDING } from "./feedbackArchive";
import { visualFilePage } from "./filePage";
import type { Source } from "@flame/runtime-client/wire";
import { mutationResult } from "@/test/runtimeClient";
import { type VisualClient } from "./client";
import type { VisualShellSessions } from "./installVisualShellFixture";
import { type FlameClient } from "@flame/runtime-client";
import {
  VISUAL_FILE_MENTION_DRAFT,
  VISUAL_WORKSPACE_ID,
  VISUAL_WORKSPACE_PATH,
  type VisualFileListState,
} from "./agentFixtureFacts";
import { type CommandResult, type ServerCapabilities } from "@flame/runtime-client/wire";

import { subagentsView } from "@/features/chat/message/subagents";
import {
  registerApprovalPolicyDataProviders,
  registerPendingInputDataProvider,
} from "@/features/agent/adapters/runtimeDataProviders";
import { registerShellDataProviders } from "@/features/shells/adapters/runtimeShells";
import { contributeAgentSurfaces } from "@/features/agent/bootstrap/index";
import { type AgentRuntimeGateway } from "@/features/agent/application/runtimeGateway";
import { projectAgentSessionSnapshot } from "@/features/agent/application/session/sessionSnapshot";
import { type AgentSessionView } from "@/features/agent/public/sessionView";
import {
  AGENT_SESSIONS_KEY,
  AGENT_SESSION_SUMMARY_KEY,
  invalidateAgentSessions,
  type AgentSessionSummary,
} from "@/features/agent/public/session";

import { AGENT_SESSIONS } from "@/features/agent/public/services";
import {
  APPROVAL_MODE_KEY,
  SESSION_APPROVAL_MODE_KEY,
  type Policy,
} from "@/features/agent/public/approvalPolicy";
import { createComposerBootstrap } from "@/features/composer/index";
import { composerKeymap } from "@/features/composer/index";
import { composerSend } from "@/features/composer/index";
import { composerToolbar } from "@/features/composer/index";
import { DraftContent } from "@/features/composer/domain/draft";
import { ComposerDraft } from "@/features/composer/domain/composerDraft";
import contextUsage from "@/features/chat/context-usage/index";
import { messageCopy } from "@/features/chat/message-actions/index";
import { messageEdit } from "@/features/chat/message-actions/index";
import { messageRegenerate } from "@/features/chat/message-actions/index";
import { builtinVisualStyles } from "@/features/theme/visualStyles/index";
import customTheme from "@/features/theme/themes/custom-theme";
import flameDark from "@/features/theme/themes/flame-dark";
import flameLight from "@/features/theme/themes/flame-light";
import { defaultAccents } from "@/features/theme/defaultAccents";
import { createGoalPlugin } from "@/features/goal/index";
import { GOAL_MATERIAL, type GoalMaterial } from "@/features/goal/application/goalReadModel";
import { workbenchChat, workbenchSettings } from "@/features/shell/workbench/index";
import shortcutsSettings from "@/features/command/shortcuts/index";
import { workspaceKeymap } from "@/features/workspace/keymap";
import { createProviderCatalogPlugin } from "@/features/providers/index";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import { loadPluginsForTest } from "@/test/kernel";
import toolViewOpener from "@/features/workspace/toolViewOpener";
import { visualRequestAnswers } from "./requestAnswers";
import { SessionPreviews } from "@/features/agent/adapters/sessionPreviews";
import { openingDraft } from "@/features/agent/adapters/runtimeContent";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { definePlugin } from "@/extensions/definePlugin";
import { visualNavigationBootstrap, visualRuntimeStream } from "./visualRuntimePorts";
import { visualRenderers } from "./visualRenderers";
import {
  WORKSPACE_FOLDERS_KEY,
  type WorkspaceFolderSummary,
} from "@/features/workspace/public/queries";
import {
  WORKSPACE_CHECKOUT_KEY,
  WORKSPACE_LIST_FILES_KEY,
  type WorkspaceCheckoutQuery,
  type WorkspaceFileEntry,
  type WorkspaceListFilesQuery,
} from "@/features/workspace/application/workspaceQueries";
import { visualCheckout } from "./worktreeSnapshot";
import {
  projectRuntimeAgentSnapshot,
  visualSessionSource,
  type RuntimeAgentSessionSnapshot,
  VISUAL_LIVE_ITEMS,
  VISUAL_HISTORY_ID,
  type VisualUpdate,
  run as visualRun,
  evidenceTimeline,
  RUNTIME_AGENT_SESSION_SNAPSHOTS,
  streamedNarrationTimeline,
  streamedReplyTimeline,
  timingReport,
  VISUAL_GOALS,
  VISUAL_ROOT_RUN_ID,
  VISUAL_SESSION_ID,
} from "./agentSessionSnapshots";
import { installVisualRuntimeServiceStatusPort } from "./installVisualRuntimeServiceStatusPort";
import { VISUAL_MODELS } from "./runtimeSnapshots";
import { VISUAL_PACKAGES } from "./componentSnapshots";
const PlanProgress = Object.values(
  import.meta.glob<{ PlanProgress: PluginComponent }>(
    "../../../../plugins/plans/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.PlanProgress;
const CodingPrompts = Object.values(
  import.meta.glob<{ CodingPrompts: PluginComponent }>(
    "../../../../plugins/coding-prompts/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.CodingPrompts;
const SelectionQuote = Object.values(
  import.meta.glob<{ SelectionQuote: PluginComponent }>(
    "../../../../plugins/selection-quote/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.SelectionQuote;
const TurnNavigation = Object.values(
  import.meta.glob<{ TurnNavigation: PluginComponent }>(
    "../../../../plugins/turn-navigation/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.TurnNavigation;
const ConversationSearch = Object.values(
  import.meta.glob<{ ConversationSearch: PluginComponent }>(
    "../../../../plugins/conversation-search/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.ConversationSearch;
const GoalEditor = Object.values(
  import.meta.glob<{ GoalEditor: PluginComponent }>(
    "../../../../plugins/goals/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.GoalEditor;
const RateResponse = Object.values(
  import.meta.glob<{ RateResponse: ComponentDefinition }>(
    "../../../../plugins/feedback/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.RateResponse;

function visualConversationExtensions(
  client: FlameClient,
  goalAuthor: Source,
  withoutPlugins: ReadonlySet<string>,
  feedback: boolean,
) {
  return definePlugin({
    name: "flame.visual.conversation-extensions",
    setup(ctx) {
      if (feedback) {
        const review = visualComponentProps(
          client,
          ctx.contributions,
          "rate-response",
          VISUAL_FEEDBACK_BINDING,
        );
        const entry = RateResponse.create({
          runtimeIdentity: client,
          component: review.component,
          signal: review.resources,
        });
        contributeLayout(ctx.contributions, "message.actions", {
          id: "rate-response",
          order: 15,
          component: () =>
            createElement(InstalledMessageAction, { ...review, entry, placement: "messageAction" }),
        });
      }
      for (const [id, entry] of [
        ["coding-prompts", CodingPrompts],
        ["selection-quote", SelectionQuote],
      ] as const) {
        if (withoutPlugins.has(id)) continue;
        const sources = visualComponentProps(client, ctx.contributions, id);
        contributeLayout(ctx.contributions, "app.overlay", {
          id,
          component: () =>
            createElement(RenderingComponent, {
              ...sources,
              entry,
              placement: "sharedClientEffect",
            }),
        });
      }
      const turns = visualComponentProps(client, ctx.contributions, "turns");
      contributeLayout(ctx.contributions, "chat.transcript.rail", {
        id: "turns",
        component: () =>
          createElement(InstalledTranscriptRail, {
            ...turns,
            entry: TurnNavigation,
            placement: "transcriptRail",
          }),
      });
      const search = visualComponentProps(client, ctx.contributions, "conversation-search");
      contributeLayout(ctx.contributions, "chat.search", {
        id: "conversation-search",
        component: () =>
          createElement(InstalledTranscriptSearch, {
            ...search,
            entry: ConversationSearch,
            placement: "transcriptSearch",
          }),
      });
      const editor = visualComponentProps(client, ctx.contributions, "edit-objective", goalAuthor);
      contributeLayout(ctx.contributions, "goal.editor", {
        id: "edit-objective",
        component: () =>
          createElement(InstalledGoalEditor, {
            ...editor,
            entry: GoalEditor,
            placement: "goalEditor",
          }),
      });
    },
  });
}

function visualPlanProgress(runtime: FlameClient) {
  return definePlugin({
    name: "flame.visual.plan-progress",
    setup(ctx) {
      const sources = visualComponentProps(runtime, ctx.contributions, "plan-progress");
      contributeLayout(ctx.contributions, "composer.status", {
        id: "plan-progress",
        component: () =>
          createElement(InstalledComposerStatus, {
            ...sources,
            entry: PlanProgress,
            placement: "composerStatus",
          }),
      });
    },
  });
}

function visualSession(
  state: VisualAgentState,
  snapshot: RuntimeAgentSessionSnapshot,
): AgentSessionSummary {
  const root = snapshot.runs.find((run) => run.id === VISUAL_ROOT_RUN_ID);
  const { workspaceId, ...source } = visualSessionSource(snapshot.projectSession);
  return {
    ...source,
    preferences: { version: "visual-preferences", favorite: false },
    title: snapshot.projectSession?.title ?? `Agent · ${state}`,
    status: root && root.status !== "finished" ? root.status : "idle",
    defaults: {
      version: "visual_defaults",
      model: {
        provider: VISUAL_MODELS[0]!.provider,
        model: VISUAL_MODELS[0]!.model,
        reasoningEffort: VISUAL_MODELS[0]!.capabilities.defaultEffort,
      },
    },
    workspace: {
      id: workspaceId,
      repositoryId: workspaceId,
      path: VISUAL_WORKSPACE_PATH,
      availability: state === "cwd-missing" ? "unavailable" : "available",
    },
    time: "2026-07-31T08:00:00.000Z",
  };
}

function visualAgentRuntimeGateway(
  state: VisualAgentState,
  snapshot: RuntimeAgentSessionSnapshot,
  initial: AgentSessionSummary,
  sessions: Map<string, AgentSessionSummary>,
  runtimeClient: () => FlameClient,
  previewAnswer: AgentRuntimeGateway["previewAnswer"],
  gateway: AgentRuntimeGateway,
  publish: () => void,
): AgentRuntimeGateway {
  const pending = new EventTarget();
  // A newly opened scene represents a different command. The real editor
  // retains previous delivery markers across page reloads.
  let rollback =
    state === "recovery" ? { key: crypto.randomUUID(), draftId: crypto.randomUUID() } : undefined;
  return {
    pendingHistory(sessionId) {
      const history = gateway.pendingHistory(sessionId);
      if (!rollback || sessionId !== initial.id) return history;
      const { key, draftId } = rollback;
      return [
        ...history,
        {
          key,
          kind: "rollback",
          historyId: "history_52785eaa-8565-4272-9248-3c706b514665",
          runId: "run_0c28a918-5c5b-46ab-b078-48c739d92835",
          scope: "history",
          recover: async () => ({
            draftId,
            userInput: [
              { kind: "text", text: "Review the last change and keep the existing tests." },
            ],
            acknowledge() {
              rollback = undefined;
              pending.dispatchEvent(new Event("change"));
            },
          }),
        },
      ];
    },
    subscribePending(notify) {
      const stop = gateway.subscribePending(notify);
      pending.addEventListener("change", notify);
      return () => {
        stop();
        pending.removeEventListener("change", notify);
      };
    },
    setSessionModel: async ({ sessionId, version, model }) => {
      const session = sessions.get(sessionId);
      if (!session || session.defaults?.version !== version)
        throw new Error("Visual defaults changed");
      sessions.set(sessionId, {
        ...session,
        defaults: { ...session.defaults, version: crypto.randomUUID(), model },
      });
      await invalidateAgentSessions([sessionId]);
    },
    createSession: async ({ workspaceId, projectId, model }) => {
      if (workspaceId !== initial.workspace.id)
        throw new Error("This scenario has no task workspaces");
      const session = {
        ...initial,
        defaults: { version: crypto.randomUUID(), model },
        projectId,
      };
      sessions.set(initial.id, session);
      return session;
    },
    loadSessionSummary: async (id, signal) => {
      signal?.throwIfAborted();
      return sessions.get(id) ?? null;
    },
    deleteSession: async ({ id }) => {
      sessions.delete(id);
    },
    setFavorite: async ({ sessionId, version, favorite }) => {
      const session = sessions.get(sessionId);
      if (!session) throw new Error("visual session not found");
      if (session.preferences.version !== version) throw new Error("Visual preferences changed");
      sessions.set(sessionId, {
        ...session,
        preferences: { version: crypto.randomUUID(), favorite },
      });
    },
    acknowledgeEffects: async ({ effectIds }) => {
      snapshot.items = snapshot.items.map((item) =>
        item.body.type === "tool" && effectIds.includes(item.id)
          ? {
              ...item,
              body: {
                ...item.body,
                effects: item.body.effects.map((effect) => ({
                  ...effect,
                  acknowledgedAt: "2026-07-31T08:03:00.000Z",
                })),
              },
            }
          : item,
      );
      publish();
    },
    previewSessionFork: (proposal, signal) => gateway.previewSessionFork(proposal, signal),
    listAvailableTaskWorktrees: (source, signal) =>
      gateway.listAvailableTaskWorktrees(source, signal),
    forkSession: (review) => gateway.forkSession(review),
    loadSessionMaterial: async () => {
      throw new Error("The visual fixture publishes the session view itself");
    },
    rollbackSession: async ({ runId, scope, openingItemId }) => {
      if (scope === "files") return {};
      const opening = [...(snapshot.earlierPage?.items ?? []), ...snapshot.items].find(
        (value) =>
          value.runId === runId &&
          value.body.type === "message" &&
          value.body.delivery?.origin === "opening",
      );
      if (opening?.body.type !== "message" || (openingItemId && openingItemId !== opening.id))
        return null;
      return {
        restoredHistoryId: VISUAL_HISTORY_ID,
        draftId: "visual_" + opening.id,
        userInput: await openingDraft(runtimeClient(), opening.body.blocks),
      };
    },
    resumeOpenings: () => [],
    prepareSteer: async (_sessionId, _historyId, runId, input) => () => {
      const mutation = mutationResult(async () => {
        document.documentElement.dataset.visualSteeredRun = runId;

        document.documentElement.dataset.visualSentInput = JSON.stringify(input);
        const steers = snapshot.inputs ?? [];
        const userItemId = `item_visual_steer_${steers.length + 1}`;
        // The Runtime keeps an accepted steer in the snapshot until the model reads it.
        snapshot.inputs = [
          ...steers,
          {
            delivery: {
              rootRunId: runId,
              userItemId,
              origin: "steer",
              sequence: String(steers.length + 1),
              acceptedAt: new Date().toISOString(),
              disposition: "pending",
              observation: "pending",
            },
            blocks: input.map((part) => {
              if (part.kind !== "text") throw new Error("Visual steering takes text input");
              return part;
            }),
          },
        ];
        return snapshot.inputs.at(-1)!.delivery;
      });
      return mutation;
    },
    previewAnswer,
    setApprovalMode: async (request) => {
      const policy = await runtimeClient().approval.setMode(request);
      queryClient.setQueryData([APPROVAL_MODE_KEY], policy);
      await replaceCachedRead({ queryKey: [SESSION_APPROVAL_MODE_KEY] });
      return policy;
    },
    forgetApprovalRule: async (ruleId, version) => {
      await runtimeClient().rules.remove({ ruleId, version });
    },
  };
}

const VISUAL_WORKSPACE_FILES: readonly WorkspaceFileEntry[] = [
  { path: "runtime/session/store.go", name: "store.go", kind: "file" },
  {
    path: "runtime/session/store_test.go",
    name: "store_test.go",
    kind: "file",
  },
  {
    path: "runtime/contract/openrpc.json",
    name: "openrpc.json",
    kind: "file",
  },
  {
    path: "apps/web/src/main.tsx",
    name: "main.tsx",
    kind: "file",
  },
  { path: "README.md", name: "README.md", kind: "file" },
];

// Literal path-fragment selection over captured presentation data; Runtime owns real search ranking.
const fileListProvider = (state: VisualFileListState | undefined) => {
  const failure =
    state === "error" ? new Error("workspace file listing is temporarily unavailable.") : undefined;
  return definePlugin({
    name: "flame.visual.file-list",
    setup(ctx) {
      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_LIST_FILES_KEY,
        fetcher: async (params) => {
          if (state !== undefined) {
            const root = document.documentElement;
            root.dataset.visualFileListAttempts = String(
              Number(root.dataset.visualFileListAttempts ?? 0) + 1,
            );
          }
          // Hold the captured read; production query state owns the loading presentation.
          if (state === "loading") return new Promise<never>(() => {});
          if (failure) throw failure;
          const { nameQuery, limit } = (params ?? {}) as WorkspaceListFilesQuery;
          const fragment = nameQuery?.toLowerCase();
          const selected =
            fragment === undefined
              ? VISUAL_WORKSPACE_FILES
              : VISUAL_WORKSPACE_FILES.filter((file) => file.path.toLowerCase().includes(fragment));
          return visualFilePage(selected.slice(0, limit));
        },
      });
    },
  });
};

const visualAgentSessions = (
  visual: VisualClient,
  runtimeClient: () => FlameClient,
  sessions: ReadonlyMap<string, AgentSessionSummary>,
) =>
  definePlugin({
    name: "flame.visual.agent-session-ports",
    provides: { sessions: AGENT_SESSIONS },
    setup(ctx) {
      contributeAgentSurfaces(ctx.contributions);
      const connection = [
        ctx.contributions,
        runtimeClient,
        visual.stream.connectionGeneration,
      ] as const;
      registerApprovalPolicyDataProviders(...connection);
      registerPendingInputDataProvider(...connection);
      registerShellDataProviders(ctx.contributions, runtimeClient);
      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_CHECKOUT_KEY,
        fetcher: async (params) =>
          visualCheckout(
            requiredParams<WorkspaceCheckoutQuery>(WORKSPACE_CHECKOUT_KEY, params).workspaceId,
          ),
      });
      ctx.contributions.add(DATA_PROVIDER, {
        key: AGENT_SESSIONS_KEY,
        fetcher: async () => [...sessions.values()],
      });
      ctx.contributions.add(DATA_PROVIDER, {
        key: AGENT_SESSION_SUMMARY_KEY,
        fetcher: async (params) =>
          sessions.get(requiredParams<string>(AGENT_SESSION_SUMMARY_KEY, params)) ?? null,
      });
      return {
        sessions: {
          getActiveSessionId: () => visual.agent.access.getActiveSessionId(),
          getLifecycleSnapshot: () => visual.agent.access.getAgentSessionLifecycleSnapshot(),
          subscribeActiveSessionId: (listener) =>
            visual.agent.access.subscribeActiveSessionId(listener),
          subscribeLifecycle: (listener) =>
            visual.agent.access.subscribeAgentSessionLifecycle(listener),
          subscribeDeleted: () => () => undefined,
          subscribeDraftOpened: visual.agent.access.subscribeDraftOpened,
          conversationKey: visual.agent.access.conversationKey,
        },
      };
    },
  });

function seedCommandOutput(
  snapshot: RuntimeAgentSessionSnapshot,
  commandOutput: string | undefined,
) {
  if (commandOutput !== undefined) {
    const command = snapshot.items.find(
      (item) => item.body.type === "tool" && item.body.tool.name === "shell",
    );
    if (!command || command.body.type !== "tool")
      throw new Error("The fixture needs a shell call to show command output");
    command.body.structured = {
      ...(command.body.structured as CommandResult),
      output: commandOutput,
    };
  }
}

type AgentProjectionStore = ReturnType<VisualClient["agent"]["projection"]["store"]["getState"]>;

// A recorded view replaces the Session's projection the way a fresh read would.
function publishVisualView(store: AgentProjectionStore, view: AgentSessionView, failure: string) {
  const id = view.session?.id;
  if (!id) throw new Error(failure);
  const refresh = store.beginViewRefresh(id, "invalidate");
  if (!refresh || store.commitViewRefresh(id, refresh, view) !== "committed")
    throw new Error(failure);
}

// Idle observes durable drafts; explicit scene seeds must retire pending restoration.
function seedComposer(
  composer: ReturnType<VisualClient["composer"]["store"]["getState"]>,
  state: VisualAgentState,
  fileListState: VisualFileListState | undefined,
) {
  if (state === "idle" && !fileListState) return;
  composer.clear();
  if (state === "pasted-text" && !fileListState) {
    const report = ComposerDraft.empty().appendText(timingReport(true), crypto.randomUUID());
    composer.checkpoint(DraftContent.fromText("Compare the two runs."), report.textBlocks);
    return;
  }
  composer.checkpoint(DraftContent.fromText(seededDraft(state, fileListState)));
}

function seededDraft(state: VisualAgentState, fileListState: VisualFileListState | undefined) {
  if (fileListState) return VISUAL_FILE_MENTION_DRAFT;
  return state === "steer" ? "Tighten the error copy and continue." : "";
}

export async function installVisualAgentFixture(
  visual: VisualClient,
  runtimeClient: () => FlameClient,
  state: VisualAgentState,
  commandOutput: string | undefined,
  snapshot: RuntimeAgentSessionSnapshot,
  capabilities: ServerCapabilities,
  fileListState?: VisualFileListState,
  arrival?: "request" | "reply" | "search" | "stream",
  withoutPlugins: ReadonlySet<string> = new Set(),
  shell?: VisualShellSessions,
) {
  const waiting =
    arrival === "request"
      ? { runs: snapshot.runs, requests: snapshot.requests, items: snapshot.items }
      : undefined;
  const evidence =
    arrival === "reply" || arrival === "search"
      ? evidenceTimeline(arrival === "search")
      : undefined;
  const stream =
    arrival !== "stream"
      ? undefined
      : state === "delegated"
        ? streamedNarrationTimeline()
        : streamedReplyTimeline(state);
  if (waiting) {
    snapshot.runs = structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS.running.runs);
    snapshot.requests = [];
    snapshot.items = snapshot.items.filter(
      (item) => !waiting.requests?.some((request) => request.itemId === item.id),
    );
  }
  if (stream) {
    snapshot.runs.push(...stream.before.runs);
    snapshot.items.push(...stream.before.items);
  }
  snapshot.items.push(...structuredClone(evidence?.initial ?? VISUAL_LIVE_ITEMS[state] ?? []));
  seedCommandOutput(snapshot, commandOutput);
  const projectless = state === "empty" || state === "runtime-down";
  const initial = visualSession(state, snapshot);
  const sessions = shell?.byId ?? new Map<string, AgentSessionSummary>();
  if (!projectless) sessions.set(initial.id, initial);
  const goalAuthor = {
    installationId: "ed7c6993-768d-454d-adf8-34fbdb263c87",
    release: "f".repeat(64),
    contributionId: "goal-workflow",
    contract: "flame.goal-workflow.v2",
    contractDigest: "a".repeat(64),
  };
  const goal = VISUAL_GOALS[state];
  queryClient.clear();
  visual.projection.store.setState({ capabilities });
  installVisualRuntimeServiceStatusPort(visual, state === "runtime-down" ? "unavailable" : "ready");
  visual.installedPlugins.access.publishSettlement({
    installations: VISUAL_PACKAGES.map(({ installation, release }) => ({
      ...installation,
      release,
    })),
    failures: new Map(),
    failure: null,
  });
  const requests = visualRequestAnswers(snapshot);
  visual.agent.dependencies = {
    ...visual.agent.dependencies,
    runtime: visualAgentRuntimeGateway(
      state,
      snapshot,
      initial,
      sessions,
      runtimeClient,
      requests.previewAnswer,
      visual.agent.dependencies.runtime,
      () =>
        publishVisualView(
          store,
          projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot)),
          "Failed to publish the acknowledged outcomes",
        ),
    ),
  };

  visual.agent.sessions.store.setState({
    openSessionIds: projectless ? [] : [VISUAL_SESSION_ID],
    lastSessionId: projectless ? "" : VISUAL_SESSION_ID,
    draftPlace: { folder: { workspaceId: VISUAL_WORKSPACE_ID, path: VISUAL_WORKSPACE_PATH } },
  });
  visual.navigation.go({ session: projectless ? "" : VISUAL_SESSION_ID });
  queryClient.setQueryDefaults([AGENT_SESSIONS_KEY], { staleTime: Infinity });
  queryClient.setQueryDefaults([WORKSPACE_FOLDERS_KEY], { staleTime: Infinity });
  queryClient.setQueryDefaults([APPROVAL_MODE_KEY], { staleTime: Infinity });
  queryClient.setQueryData<WorkspaceFolderSummary[]>([WORKSPACE_FOLDERS_KEY], []);
  queryClient.setQueryData<Policy>([APPROVAL_MODE_KEY], await runtimeClient().approval.getMode());
  await loadPluginsForTest(
    flameLight(visual.theme.access.preference),
    defaultAccents,
    flameDark(visual.theme.access.preference),
    customTheme(visual.theme.access.preference),
    ...builtinVisualStyles,
    visualAgentSessions(visual, runtimeClient, sessions),
    createProviderCatalogPlugin(runtimeClient),
    visualRuntimeStream(visual),
    visualNavigationBootstrap(visual),
    createComposerBootstrap(visual.composer),
    composerKeymap(visual.agent.access, visual.composer.access),
    composerToolbar,
    contextUsage,
    composerSend,
    visualConversationExtensions(runtimeClient(), goalAuthor, withoutPlugins, state === "feedback"),
    workbenchChat,
    workbenchSettings(visual.workspace.access),
    shortcutsSettings(visual.workspace.access),
    workspaceKeymap(visual.workspace.access),
    messageCopy,
    messageEdit,
    messageRegenerate,
    createGoalPlugin(
      visual.agent.access,
      visual.composer.access,
      visual.runtime,
      runtimeClient,
      visual.goals,
      visual.messages,
    ),
    visualPlanProgress(runtimeClient()),
    subagentsView,
    toolViewOpener(visual.workspace.access),
    await visualRenderers(
      runtimeClient,
      (state === "genui-report" || state === "form-replies") && !withoutPlugins.has("genui"),
    ),
    fileListProvider(fileListState),
  );
  queryClient.setQueryData([AGENT_SESSIONS_KEY], [...sessions.values()]);

  seedComposer(visual.composer.store.getState(), state, fileListState);

  let view = projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot));
  view = {
    ...view,
    shared: {
      ...view.shared,
      [GOAL_MATERIAL]: {
        historyId: VISUAL_HISTORY_ID,
        current: goal ? { ...goal, author: goalAuthor } : null,
      } satisfies GoalMaterial,
    },
  };

  const store = visual.agent.projection.store.getState();
  store.ensureSession(VISUAL_SESSION_ID);
  publishVisualView(store, view, `Failed to install visual agent state "${state}"`);
  if (shell) {
    shell.copied = (session) => {
      const source = projectRuntimeAgentSnapshot(snapshot);
      const scope = { sessionId: session.id, historyId: session.historyId };
      const copy = projectAgentSessionSnapshot({
        ...source,
        session,
        items: source.items.map((item) => ({ ...item, ...scope })),
        runs: source.runs.map((run) => ({ ...run, ...scope })),
      });
      store.ensureSession(session.id);
      publishVisualView(store, copy, "Failed to publish the copied session");
    };
  }
  const rootStopPresentation = new URLSearchParams(location.search).get("root-stop");
  let rootStopInvocations = 0;
  const cancelPresentation = new URLSearchParams(location.search).get("subagent-cancel");
  let cancelInvocations = 0;
  const cancelVisualRun = (runId: string) => {
    document.documentElement.dataset.visualCanceledRun = runId;
    document.documentElement.dataset.visualCancelCalls = String(++cancelInvocations);
    if (cancelPresentation === "unavailable") {
      installVisualRuntimeServiceStatusPort(visual, "unavailable");
      return true;
    }
    if (cancelPresentation !== "settled") return true;
    const captured = snapshot.runs.find((run) => run.id === runId);
    if (!captured || captured.status === "finished")
      throw new Error("The subagent fixture requires an unfinished captured run");
    snapshot.runs = snapshot.runs.map((run) => {
      if (run.id !== runId) return run;
      const finished = {
        ...run,
        status: "finished" as const,
        finishedAt: "2026-07-31T08:02:00.000Z",
        outcome: {
          kind: "canceled" as const,
          detail: "The isolated fixture canceled this run.",
        },
      };
      return visualRun("finished", finished);
    });
    snapshot.requests = snapshot.requests?.filter((request) => request.runId !== runId);
    publishVisualView(
      store,
      projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot)),
      "Failed to publish the captured subagent outcome",
    );
    return true;
  };
  const stopVisualRoot = () => {
    document.documentElement.dataset.visualStoppedRoot = VISUAL_ROOT_RUN_ID;
    document.documentElement.dataset.visualRootStopCalls = String(++rootStopInvocations);
    if (rootStopPresentation === "unavailable") {
      installVisualRuntimeServiceStatusPort(visual, "unavailable");
      return false;
    }
    if (rootStopPresentation === "settled") {
      const root = snapshot.runs[0];
      if (
        snapshot.runs.length !== 1 ||
        root?.id !== VISUAL_ROOT_RUN_ID ||
        root.status === "finished"
      )
        throw new Error("The stop fixture requires one unfinished captured root Run");
      const finished = {
        ...root,
        status: "finished" as const,
        finishedAt: "2026-07-31T08:02:00.000Z",
        outcome: {
          kind: "canceled" as const,
          detail: "The isolated fixture stopped this Run.",
        },
      };
      snapshot.runs = [visualRun("finished", finished)];
      snapshot.requests = [];
      const stoppedView = projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot));
      publishVisualView(store, stoppedView, "Failed to publish the captured root outcome");
    }
    return true;
  };
  const stopping = new Set<string>();
  const stopReaders = new Set<() => void>();
  visual.agent.dependencies = {
    ...visual.agent.dependencies,
    stops: {
      request: ({ runId }) => {
        stopping.add(runId);
        for (const notify of stopReaders) notify();
        return runId === VISUAL_ROOT_RUN_ID ? stopVisualRoot() : cancelVisualRun(runId);
      },
      isRequested: (runId) => stopping.has(runId),
      subscribe: (notify) => {
        stopReaders.add(notify);
        return () => stopReaders.delete(notify);
      },
    },
  };
  store.setActions(VISUAL_SESSION_ID, {
    retryOpening: () => null,
    loadEarlier: async () => {
      snapshot.items = [...(snapshot.earlierPage?.items ?? []), ...snapshot.items];
      snapshot.earlierPage = undefined;
      publishVisualView(
        store,
        projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot)),
        "Failed to publish the earlier history",
      );
    },
    send: (input) => {
      document.documentElement.dataset.visualSentInput = JSON.stringify(input);
      return Promise.resolve({
        status: "accepted",
        sessionId: VISUAL_SESSION_ID,
        historyId: VISUAL_HISTORY_ID,
        runId: VISUAL_ROOT_RUN_ID,
        userItemId: "item_visual_submitted",
      });
    },
    respond: (submission, onSettled) => {
      document.documentElement.dataset.visualResumedItem = requests.answer(submission);
      document.documentElement.dataset.visualResumedRun = submission.rootRunId;
      document.documentElement.dataset.visualResumedResponse = JSON.stringify(
        submission.answers[0] ?? null,
      );
      onSettled?.();
      publishVisualView(
        store,
        projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot)),
        "Failed to publish the visual Runtime response",
      );
      return true;
    },
  });

  const previews = new SessionPreviews();
  const deliver = (update: VisualUpdate) => () => {
    if ("delta" in update) {
      previews.append(update.delta);
      store.setPreviews(VISUAL_SESSION_ID, previews.snapshot());
      return;
    }
    store.setPreviews(VISUAL_SESSION_ID, []);
    for (const item of update.items) {
      const index = snapshot.items.findIndex((value) => value.id === item.id);
      if (index < 0) snapshot.items.push(item);
      else snapshot.items[index] = item;
    }
    const finished = update.run;
    if (finished)
      snapshot.runs = snapshot.runs.map((value) => (value.id === finished.id ? finished : value));
    publishVisualView(
      store,
      {
        ...projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot)),
        shared: view.shared,
      },
      "Failed to publish visual evidence",
    );
  };
  return {
    view,
    delivery: waiting
      ? {
          label:
            state === "waiting" ? "Deliver approval in 3 seconds" : "Deliver question in 3 seconds",
          cadenceMs: 3000,
          updates: [
            () => {
              snapshot.runs = waiting.runs;
              snapshot.requests = waiting.requests;
              snapshot.items = waiting.items;
              publishVisualView(
                store,
                projectAgentSessionSnapshot(projectRuntimeAgentSnapshot(snapshot)),
                "Failed to publish the arriving request",
              );
            },
          ],
        }
      : evidence
        ? {
            label: "Deliver evidence updates",
            cadenceMs: 3000,
            updates: evidence.updates.map(deliver),
          }
        : stream && {
            label: "Stream a reply in 3 seconds",
            cadenceMs: 80,
            updates: stream.updates.map(deliver),
          },
  };
}
