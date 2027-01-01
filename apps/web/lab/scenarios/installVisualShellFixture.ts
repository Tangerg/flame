import type { VisualClient } from "./client";
import { queryClient } from "@/lib/queryClient";
import type { FlameClient, SessionCard } from "@flame/runtime-client";
import type {
  Forked,
  HistoryPreview,
  PreviewRestoreRequest,
  UpdateSessionRequest,
} from "@flame/runtime-client/wire";
import { createElement, type FunctionComponent, useMemo, useRef } from "react";
import type {
  ClientCommand,
  FoundMessages,
  PluginComponentProps,
  SessionActionInput,
  WorkbenchContext,
} from "@flame/component-sdk";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { registerPendingInputDataProvider } from "@/features/agent/adapters/runtimeDataProviders";
import {
  RenameSession,
  SessionTransfers,
} from "../../../../plugins/trajectory/component/component";
import trajectoryDeclaration from "../../../../plugins/trajectory/package/io.github.tangerg.flame/declaration.json";
import {
  RenderingComponent,
  InstalledSessionActionComponent,
} from "@/features/plugins/ui/InstalledComponent";
import {
  AGENT_SESSIONS_KEY,
  AGENT_SESSION_SUMMARY_KEY,
  type AgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";
import commandMenu from "@/features/command/menu/index";
import shortcuts from "@/features/command/shortcuts/index";
import { useCommandMenuStore } from "@/features/command/menu/application/commandMenuState";
import { FOUND_MESSAGES_KEY } from "@/features/command/public/messageSearch";
import { defaultCommands } from "@/features/command/defaultCommands";
import {
  sidebarActivity,
  sidebarActions,
  sidebarFooter,
  sidebarFolders,
} from "@/features/sidebar/index";
import flameDark from "@/features/theme/themes/flame-dark";
import flameLight from "@/features/theme/themes/flame-light";
import { defaultAccents } from "@/features/theme/defaultAccents";
import {
  WORKSPACE_FOLDERS_KEY,
  WORKSPACE_LIST_FILES_KEY,
  type WorkspaceFolderSummary,
} from "@/features/workspace/application/workspaceQueries";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { dataKey } from "@/extensions/dataQuery";
import { SESSION_ACTION } from "@/features/navigation/public/sessionActions";
import { definePlugin } from "@/extensions/definePlugin";
import type { AnyPlugin } from "dougong";
import type {
  VisualMessageSearch,
  VisualShellOverlay,
  VisualWorkIndexState,
} from "./shellFixtureStates";
import { loadPluginsForTest } from "@/test/kernel";
import { visualFilePage } from "./filePage";
import { installVisualRuntimeServiceStatusPort } from "./installVisualRuntimeServiceStatusPort";
import { visualComponentProps } from "./installedComponentProps";
import { visualNavigationBootstrap, visualRuntimeStream } from "./visualRuntimePorts";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";
import {
  VISUAL_CAPABILITIES,
  VISUAL_NOW,
  VISUAL_WORKSPACE_ID,
  VISUAL_WORKSPACE_PATH,
  VISUAL_WORKSPACE,
  VISUAL_RUNTIME_FOLDER,
  VISUAL_LOCAL_CHECKOUT,
} from "./agentFixtureFacts";
import { taskWorkspaceId, type VisualWorktrees } from "./worktreeSnapshot";

const ARCHIVE_TITLE = "Runtime protocol review · March";
const ACTIVE_SESSION_ID = "visual-shell-active";

const FOLDERS: WorkspaceFolderSummary[] = [
  {
    ...VISUAL_WORKSPACE,
    name: "scope",
    sessionCount: 6,
  },
  {
    ...VISUAL_RUNTIME_FOLDER,
    name: "runtime-lab",
    sessionCount: 2,
  },
];

const SESSIONS: AgentSessionSummary[] = [
  session(
    ACTIVE_SESSION_ID,
    "Refine Runtime protocol",
    "idle",
    VISUAL_WORKSPACE_PATH,
    "14:29",
    true,
  ),
  session(
    "visual-shell-running",
    "Align desktop shell and Work Index",
    "running",
    VISUAL_WORKSPACE_PATH,
    "14:18",
  ),
  session(
    "visual-shell-waiting",
    "Review cancellation ownership",
    "waiting",
    VISUAL_WORKSPACE_PATH,
    "11:30",
  ),
  session(
    "visual-shell-long",
    "Validate a deliberately long mixed CJK / English session title without breaking the row",
    "idle",
    VISUAL_WORKSPACE_PATH,
    "2026-07-30T14:30:00Z",
  ),
  session(
    "visual-shell-checks",
    "Close conformance gates",
    "idle",
    VISUAL_WORKSPACE_PATH,
    "2026-07-29T14:30:00Z",
  ),
  session(
    "visual-shell-more",
    "Remove compatibility residue",
    "idle",
    VISUAL_WORKSPACE_PATH,
    "2026-07-28T14:30:00Z",
  ),
  session(
    "visual-shell-runtime",
    "Trace replay recovery",
    "idle",
    VISUAL_RUNTIME_FOLDER.path,
    "2026-07-27T14:30:00Z",
  ),
  session(
    "visual-shell-scratch",
    "Inspect an unregistered checkout",
    "idle",
    "/Users/visual/scratch",
    "2026-07-25T14:30:00Z",
  ),
  session("visual-shell-adrift", "Draft a release note", "idle", "", "2026-07-24T14:30:00Z"),
];

const MESSAGES: { sessionId: string; excerpt: string }[] = [
  {
    sessionId: "visual-shell-running",
    excerpt:
      "…The shell keeps the last answer while the protocol reconnects, so a replay never clears the Work Index. Each replay starts from the committed cursor…",
  },
  {
    sessionId: "visual-shell-long",
    excerpt: "重连之后，protocol 会先补发缺失的事件（replay），界面不用自己拼接历史。",
  },
  { sessionId: "visual-shell-runtime", excerpt: "Yes, replay works again." },
];

/** Finds the messages with every word, and where the words are. */
function findMessages(query: string): FoundMessages["messages"] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  return MESSAGES.flatMap(({ sessionId, excerpt }, index) => {
    const text = excerpt.toLowerCase();
    if (!words.every((word) => text.includes(word))) return [];
    const found = words
      .flatMap((word) =>
        Array.from(text.matchAll(new RegExp(RegExp.escape(word), "g")), ({ index: start }) => ({
          start,
          end: start + word.length,
        })),
      )
      .sort((a, b) => a.start - b.start);
    const sentAt = new Date(VISUAL_NOW - (index + 1) * 90 * 60_000).toISOString();
    return [{ sessionId, itemId: `visual-message-${index}`, sentAt, excerpt, found }];
  });
}

export class VisualShellSessions {
  readonly byId = new Map<string, AgentSessionSummary>();
  readonly folders: WorkspaceFolderSummary[] = [];
  copied?: (copy: SessionCard["session"]) => void;
  private unavailable?: string;
  private version = 7;

  constructor(
    readonly state: VisualWorkIndexState,
    private rename: string | null,
  ) {
    if (state === "populated") {
      this.folders.push(...FOLDERS);
      for (const row of SESSIONS) {
        this.byId.set(row.id, row);
      }
    }
  }

  get rows() {
    return Array.from(this.byId.values());
  }

  includeWorktrees(trees: VisualWorktrees, matchingTitles: boolean) {
    if (this.state !== "populated") return;
    if (matchingTitles) {
      const title = this.byId.get(ACTIVE_SESSION_ID)!.title;
      trees.matchTitles(title);
      const { id, path } = VISUAL_LOCAL_CHECKOUT;
      const name = path.split("/").at(-1)!;
      this.folders.push({ id, kind: "local", name, path, sessionCount: 1 });
      const local = session("visual-local-checkout", title, "idle", path, "14:26");
      this.byId.set(local.id, {
        ...local,
        workspace: { id, kind: "local", path, availability: "available" },
      });
    }
    for (const task of trees.list({ sourceId: VISUAL_WORKSPACE_ID }).items) {
      const id = task.workspaceId;
      const location = id ? trees.workspace(id) : undefined;
      const path = location?.root.hostPath;
      if (!id || !location || !path) continue;
      const { kind, name, sessionCount } = location;
      this.folders.push({ id, kind, name, path, sessionCount });
      for (const { session: row, activity } of trees.sessions({ workspaceId: id }).items) {
        this.byId.set(row.id, {
          ...session(row.id, row.title, activity, path, row.lastActivityAt),
          isolated: true,
          workspace: { id, kind, path, repositoryId: task.sourceId, availability: "available" },
        });
      }
    }
  }

  get catalog(): SessionCard[] {
    return this.rows.map(
      ({
        time,
        workspace,
        defaults,
        preferences,
        id,
        title,
        status,
        version,
        historyId,
        isolated,
      }) => ({
        session: {
          id,
          title,
          version,
          historyId,
          isolated,
          workspaceId: workspace.id,
          lastActivityAt: time,
          createdAt: time,
          updatedAt: time,
        },
        activity: status,
        defaults,
        preferences,
        openRequests: 0,
        hasFailedChild: false,
      }),
    );
  }

  beforeRead(id: string) {
    if (id !== this.unavailable) return;
    this.unavailable = undefined;
    throw new VisualRefusal("unavailable", "Session unavailable");
  }

  update({ sessionId, version, title }: UpdateSessionRequest) {
    const row = this.byId.get(sessionId);
    if (!row) throw new VisualRefusal("not_found", "Session not found", true);
    const scenario = this.rename;
    this.rename = null;
    if (scenario === "changed" || scenario === "unread") {
      this.replace({ ...row, title: "Runtime protocol review · April" });
      if (scenario === "unread") this.unavailable = sessionId;
      throw new VisualRefusal("version_conflict", "The session changed.", true);
    }
    if (row.version !== version) {
      throw new VisualRefusal("version_conflict", "The session changed.", true);
    }
    const saved = this.replace({ ...row, title: title ?? row.title }).session;
    if (scenario === "checking") throw VisualLostReply.checking(saved);
    return saved;
  }

  restore() {
    const row = SESSIONS.find(({ id }) => id === ACTIVE_SESSION_ID)!;
    return this.replace({ ...row, historyId: "imported-history", title: ARCHIVE_TITLE }).session;
  }

  fork({ proposal, worktree, preview }: HistoryPreview, trees: VisualWorktrees): Forked {
    const row = this.byId.get(proposal.sessionId);
    if (!row || row.historyId !== proposal.historyId || row.version !== proposal.sourceVersion) {
      throw new VisualRefusal("version_conflict", "The session changed.", true);
    }
    const target = worktree?.plannedRoot;
    const copy = session(
      preview.id,
      row.title,
      "idle",
      target?.hostPath ?? row.workspace.path,
      "14:30",
    );
    copy.workspace.id = target ? taskWorkspaceId(target.id) : row.workspace.id;
    copy.workspace.kind = worktree ? "task" : row.workspace.kind;
    copy.workspace.repositoryId = row.workspace.repositoryId;
    copy.isolated = !!worktree || row.isolated;
    const saved = this.replace(copy);
    if (worktree) trees.registerFork(worktree, saved);
    this.copied?.(saved.session);
    return {
      source: { sessionId: row.id, historyId: row.historyId },
      session: saved.session,
      remap: {
        ref: "visual-remap-" + preview.id,
        bytes: "2",
        mediaType: "application/json",
        purpose: "result",
        sha256: "0".repeat(64),
      },
    };
  }

  private replace(row: AgentSessionSummary) {
    const next = { ...row, version: "visual_" + ++this.version };
    this.byId.set(next.id, next);
    queryClient.setQueryData(dataKey(AGENT_SESSIONS_KEY), this.rows);
    queryClient.setQueryData(dataKey(AGENT_SESSION_SUMMARY_KEY, next.id), next);
    return this.catalog.find(({ session }) => session.id === next.id)!;
  }
}

function session(
  id: string,
  title: string,
  status: AgentSessionSummary["status"],
  cwd: string,
  time: string,
  favorite = false,
): AgentSessionSummary {
  return {
    id,
    historyId: "history-" + id,
    isolated: false,
    version: "visual_7",
    title,
    status,
    workspace: {
      id: FOLDERS.find((folder) => folder.path === cwd)?.id,
      repositoryId: cwd === VISUAL_WORKSPACE_PATH ? VISUAL_WORKSPACE_ID : undefined,
      path: cwd,
      availability: "available",
    },
    defaults: { version: "visual-defaults-" + id },
    preferences: { version: "visual-preference-" + id, favorite },
    time: time.includes("T") ? time : `2026-07-31T${time}:00Z`,
  };
}

function pending<T>(): Promise<T> {
  return new Promise<T>(() => {});
}

function dataProviderPlugin(
  sessions: VisualShellSessions,
  runtimeClient: () => FlameClient,
  visual: VisualClient,
  messageSearch: VisualMessageSearch | null,
): AnyPlugin {
  const { state } = sessions;
  return definePlugin({
    name: "flame.visual.work-index-data",
    setup(ctx) {
      registerPendingInputDataProvider(
        ctx.contributions,
        runtimeClient,
        visual.stream.connectionGeneration,
      );
      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_FOLDERS_KEY,
        fetcher: async () => {
          if (state === "loading") return pending<WorkspaceFolderSummary[]>();
          if (state === "error") {
            throw new Error("Visual fixture Runtime connection unavailable");
          }
          return sessions.folders;
        },
      });
      ctx.contributions.add(DATA_PROVIDER, {
        key: AGENT_SESSIONS_KEY,
        fetcher: async () => sessions.rows,
      });
      ctx.contributions.add(DATA_PROVIDER, {
        key: AGENT_SESSION_SUMMARY_KEY,
        fetcher: async (params) => {
          const id = requiredParams<string>(AGENT_SESSION_SUMMARY_KEY, params);
          return sessions.byId.get(id) ?? null;
        },
      });
      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_LIST_FILES_KEY,
        fetcher: async () => visualFilePage([]),
      });
      ctx.contributions.add(DATA_PROVIDER, {
        key: FOUND_MESSAGES_KEY,
        fetcher: async (query): Promise<FoundMessages> => {
          if (messageSearch === "failed") throw new Error("Visual message search failed");
          return {
            messages: findMessages(requiredParams<string>(FOUND_MESSAGES_KEY, query)),
            incomplete: messageSearch === "incomplete",
          };
        },
      });
    },
  });
}

function sessionActionsPlugin(runtimeClient: () => FlameClient, longTitle: boolean): AnyPlugin {
  return definePlugin({
    name: "flame.visual.session-actions",
    setup(ctx) {
      const lifetime = ctx.contributions.child("visual-rename-session");
      const sources = visualComponentProps(runtimeClient(), lifetime, "rename-session");
      const entry = trajectoryDeclaration.components.find(({ id }) => id === "rename-session");
      if (!entry) throw new Error('published trajectory declaration has no "rename-session"');
      function VisualRename({ context, locale, input }: PluginComponentProps) {
        if (!context.sessionTarget) throw new Error("Missing session for rename");
        const { id, historyId } = context.sessionTarget;
        return createElement(RenameSession, {
          context: { ...context, runtime: runtimeClient(), sessionId: id, historyId },
          locale,
          input: input as SessionActionInput,
        });
      }
      lifetime.add(SESSION_ACTION, {
        id: "package:visual:rename-session",
        title: longTitle
          ? "Rename this session for the cross-workspace operations and records review"
          : entry.title,
        localizedTitles: longTitle
          ? { ...entry.localizedTitles, zh: "为跨工作区运营与记录审查重新命名当前会话" }
          : entry.localizedTitles,
        component: ({ session, input }) =>
          createElement(InstalledSessionActionComponent, {
            ...sources,
            entry: VisualRename,
            session,
            input,
          }),
      });
    },
  });
}

/** Installs a client effect. `opening` is the command it runs as soon as it is registered. */
function clientEffectPlugin(
  runtime: FlameClient,
  componentId: string,
  Effect: FunctionComponent<PluginComponentProps>,
  opening?: { command: string; file: string | null },
  host?: Pick<WorkbenchContext, "openSession">,
): AnyPlugin {
  return definePlugin({
    name: `flame.visual.${componentId}`,
    setup(ctx) {
      const lifetime = ctx.contributions.child(componentId);
      const sources = visualComponentProps(runtime, lifetime, componentId);
      function OpenedEffect({ context, ...props }: PluginComponentProps) {
        const open = useRef(opening);
        const capture = useMemo(
          () => ({
            ...context,
            ...host,
            runtime,
            registerCommand(command: ClientCommand) {
              const stop = context.registerCommand(command);
              const { current } = open;
              if (current?.command === command.id) {
                open.current = undefined;
                void command.run({
                  signal: context.signal,
                  pickTextFile: async () => current.file,
                });
              }
              return stop;
            },
          }),
          [context],
        );
        return createElement(Effect, { ...props, context: capture });
      }
      contributeLayout(lifetime, "app.overlay", {
        id: componentId,
        component: () =>
          createElement(RenderingComponent, {
            ...sources,
            placement: "clientEffect",
            entry: OpenedEffect,
          }),
      });
    },
  });
}

/** Holds an archive of a listed session, and an import of it that was never confirmed. */
function restoringRuntime(runtime: FlameClient, sessions: VisualShellSessions): FlameClient {
  const local = sessions.catalog.find(({ session }) => session.id === ACTIVE_SESSION_ID);
  return {
    ...runtime,
    content: {
      ...runtime.content,
      stage: async () => ({
        value: {
          purpose: "restore",
          ref: "visual-archive",
          sha256: "0".repeat(64),
          mediaType: "application/json",
          bytes: "0",
          expiresAt: "2099-01-01T00:00:00Z",
        },
      }),
    },
    workspaces: {
      ...runtime.workspaces,
      resolve: async () => ({
        id: VISUAL_WORKSPACE_ID,
        name: "scope",
        root: { label: "~/scope", hostPath: VISUAL_WORKSPACE_PATH },
      }),
    },
    history: {
      ...runtime.history,
      pendingRestores: () =>
        local
          ? [
              {
                idempotencyKey: "visual-restore",
                intent: { kind: "restore", mode: "replace" },
                recover: async () => ({ session: { ...local.session, title: ARCHIVE_TITLE } }),
              },
            ]
          : [],
      restore: async () => ({ session: sessions.restore() }),
      previewRestore: async (request: PreviewRestoreRequest) => ({
        ...request,
        blockedBy: [],
        items: 128,
        preview: { id: "visual-restore", condition: "", expiresAt: "2099-01-01T00:00:00Z" },
        roots: 9,
        sessionId: ACTIVE_SESSION_ID,
        unresolved: [],
      }),
    },
  } as unknown as FlameClient;
}

export async function installVisualShellFixture(
  visual: VisualClient,
  runtimeClient: () => FlameClient,
  sessions: VisualShellSessions,
  sidebarOpen: boolean,
  overlay: VisualShellOverlay | null = null,
  longSessionAction = false,
  messageSearch: VisualMessageSearch | null = null,
): Promise<void> {
  const { state } = sessions;
  queryClient.clear();
  queryClient.setQueryDefaults(dataKey(WORKSPACE_FOLDERS_KEY), { retry: false });
  queryClient.setQueryDefaults(dataKey(AGENT_SESSIONS_KEY), { retry: false });

  installVisualRuntimeServiceStatusPort(visual);
  visual.projection.store.setState({ capabilities: VISUAL_CAPABILITIES });
  visual.agent.sessions.store.setState({
    openSessionIds: state === "populated" ? [ACTIVE_SESSION_ID] : [],
    lastSessionId: "",
  });
  visual.navigation.go({ session: state === "populated" ? ACTIVE_SESSION_ID : "" });
  visual.workspace.layout.setState({
    sidebarCollapsed: !sidebarOpen,
    sidebarWidth: null,
  });

  await loadPluginsForTest(
    visualRuntimeStream(visual),
    visualNavigationBootstrap(visual),
    sessionActionsPlugin(runtimeClient, longSessionAction),
    dataProviderPlugin(sessions, runtimeClient, visual, messageSearch),
    flameLight(visual.theme.access.preference),
    defaultAccents,
    flameDark(visual.theme.access.preference),
    ...(overlay === "import"
      ? [
          clientEffectPlugin(
            restoringRuntime(runtimeClient(), sessions),
            "session-transfers",
            SessionTransfers,
            {
              command: "import-json",
              file: JSON.stringify({
                session: { id: ACTIVE_SESSION_ID, title: ARCHIVE_TITLE },
              }),
            },
            { openSession: async () => "opened" },
          ),
        ]
      : []),
    shortcuts(visual.workspace.access),
    defaultCommands(
      visual.agent.access,
      visual.composer.access,
      visual.workspace.access,
      visual.projects.access,
      visual.navigation,
      visual.theme.access,
    ),
    commandMenu,
    sidebarActions,
    sidebarFolders,
    sidebarActivity,
    sidebarFooter,
  );

  const menu = useCommandMenuStore.getState();
  if (overlay === "search") {
    menu.setOpen(true, "workbench");
    menu.setQuery("replay");
  } else {
    menu.setOpen(overlay === "commands");
  }
}
