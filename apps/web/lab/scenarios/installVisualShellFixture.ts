import type { Scheme } from "@/lib/appearance";
import { type VisualClient } from "./client";
import { queryClient } from "@/lib/queryClient";
import { type FlameClient, RpcConnectionError, type SessionCard } from "@flame/runtime-client";
import type {
  Forked,
  HistoryPreview,
  PreviewRestoreRequest,
  UpdateSessionRequest,
} from "@flame/runtime-client/wire";
import { createElement, type FunctionComponent, useMemo, useRef } from "react";
import type {
  ClientCommand,
  PluginComponentProps,
  SessionActionInput,
  WorkbenchContext,
} from "@flame/component-sdk";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { SessionSearch } from "../../../../plugins/session-search/component/component";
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
} from "@/features/agent/public/session";
import commandMenu from "@/features/command/menu/index";
import shortcuts from "@/features/command/shortcuts/index";
import { useCommandMenuStore } from "@/features/command/menu/application/commandMenuState";
import { defaultCommands } from "@/features/command/defaultCommands";
import { sidebarActivity } from "@/features/sidebar/index";
import { sidebarActions } from "@/features/sidebar/index";
import { sidebarFooter } from "@/features/sidebar/index";
import { sidebarFolders } from "@/features/sidebar/index";
import { builtinVisualStyles } from "@/features/theme/visualStyles/index";
import flameDark from "@/features/theme/themes/flame-dark";
import flameLight from "@/features/theme/themes/flame-light";
import { defaultAccents } from "@/features/theme/defaultAccents";
import {
  WORKSPACE_FOLDERS_KEY,
  type WorkspaceFolderSummary,
} from "@/features/workspace/public/queries";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { SESSION_ACTION } from "@/features/navigation/public/sessionActions";
import { definePlugin } from "@/extensions/definePlugin";
import { type AnyPlugin } from "dougong";
import type {
  VisualFinderTrouble,
  VisualShellOverlay,
  VisualWorkIndexState,
} from "./shellFixtureStates";
import { loadPluginsForTest } from "@/test/kernel";
import { installVisualRuntimeServiceStatusPort } from "./installVisualRuntimeServiceStatusPort";
import { visualComponentProps } from "./installedComponentProps";
import { visualNavigationBootstrap, visualRuntimeStream } from "./visualRuntimePorts";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";
import { VISUAL_CAPABILITIES, VISUAL_NOW, VISUAL_WORKSPACE_ID } from "./agentFixtureFacts";
import { taskWorkspaceId, type VisualWorktrees } from "./worktreeSnapshot";

const ARCHIVE_TITLE = "Runtime protocol review · March";
const ACTIVE_SESSION_ID = "visual-shell-active";

const FOLDERS: WorkspaceFolderSummary[] = [
  {
    id: VISUAL_WORKSPACE_ID,
    path: "/Users/visual/scope",
    name: "scope",
    sessionCount: 6,
  },
  {
    id: "workspace-/Users/visual/runtime",
    path: "/Users/visual/runtime",
    name: "runtime-lab",
    sessionCount: 2,
  },
];

const SESSIONS: AgentSessionSummary[] = [
  session(
    ACTIVE_SESSION_ID,
    "Refine Runtime protocol",
    "idle",
    "/Users/visual/scope",
    "14:29",
    true,
  ),
  session(
    "visual-shell-running",
    "Align desktop shell and Work Index",
    "running",
    "/Users/visual/scope",
    "14:18",
  ),
  session(
    "visual-shell-waiting",
    "Review cancellation ownership",
    "waiting",
    "/Users/visual/scope",
    "11:30",
  ),
  session(
    "visual-shell-long",
    "Validate a deliberately long mixed CJK / English session title without breaking the row",
    "idle",
    "/Users/visual/scope",
    "2026-07-30T14:30:00Z",
  ),
  session(
    "visual-shell-checks",
    "Close conformance gates",
    "idle",
    "/Users/visual/scope",
    "2026-07-29T14:30:00Z",
  ),
  session(
    "visual-shell-more",
    "Remove compatibility residue",
    "idle",
    "/Users/visual/scope",
    "2026-07-28T14:30:00Z",
  ),
  session(
    "visual-shell-runtime",
    "Trace replay recovery",
    "idle",
    "/Users/visual/runtime",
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
      for (const row of SESSIONS) this.byId.set(row.id, row);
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
      const name = "c41f09b2743a49f9b03c14e6dcb11d2e";
      const path = "/Users/visual/" + name;
      const id = "workspace-" + path;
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
    if (row.version !== version)
      throw new VisualRefusal("version_conflict", "The session changed.", true);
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
    if (!row || row.historyId !== proposal.historyId || row.version !== proposal.sourceVersion)
      throw new VisualRefusal("version_conflict", "The session changed.", true);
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
    queryClient.setQueryData([AGENT_SESSIONS_KEY], this.rows);
    queryClient.setQueryData([AGENT_SESSION_SUMMARY_KEY, next.id], next);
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
      repositoryId: cwd === "/Users/visual/scope" ? VISUAL_WORKSPACE_ID : undefined,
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

/** Loses the connection after it has listed the sessions so many times. */
function losingRuntime(runtime: FlameClient, answers: number): FlameClient {
  let left = answers;
  const list: FlameClient["sessions"]["list"] = (...request) => {
    const sessions = runtime.sessions.list(...request);
    return {
      ...sessions,
      async autoPagingToArray() {
        if (left === 0) throw new RpcConnectionError("Visual connection lost");
        left -= 1;
        return sessions.autoPagingToArray();
      },
    };
  };
  return { ...runtime, sessions: { ...runtime.sessions, list } } as FlameClient;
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
        root: { label: "~/scope", hostPath: "/Users/visual/scope" },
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
  theme: Scheme,
  sidebarOpen: boolean,
  overlay: VisualShellOverlay | null = null,
  longSessionAction = false,
  finderTrouble: VisualFinderTrouble | null = null,
): Promise<void> {
  const { state } = sessions;
  if (state === "populated" && finderTrouble === "pages") {
    for (let zone = 1; zone <= 23; zone++) {
      const row = session(
        `freight-${zone}`,
        `Freight estimate for zone ${zone}`,
        "idle",
        "/Users/visual/scope",
        new Date(VISUAL_NOW - zone * 3_600_000).toISOString(),
      );
      sessions.byId.set(row.id, row);
    }
  }
  queryClient.clear();
  queryClient.setQueryDefaults([WORKSPACE_FOLDERS_KEY], { retry: false });
  queryClient.setQueryDefaults([AGENT_SESSIONS_KEY], { retry: false });

  installVisualRuntimeServiceStatusPort(visual);
  visual.projection.store.setState({ capabilities: VISUAL_CAPABILITIES });
  visual.agent.sessions.store.setState({
    openSessionIds: state === "populated" ? [ACTIVE_SESSION_ID] : [],
    lastSessionId: "",
  });
  visual.navigation.go({ session: state === "populated" ? ACTIVE_SESSION_ID : "" });
  visual.theme.store.setState({ theme, visualStyle: "flame" });
  visual.workspace.layout.setState({
    sidebarCollapsed: !sidebarOpen,
    sidebarLayout: null,
  });

  await loadPluginsForTest(
    visualRuntimeStream(visual),
    visualNavigationBootstrap(visual),
    sessionActionsPlugin(runtimeClient, longSessionAction),
    dataProviderPlugin(sessions, runtimeClient, visual),
    flameLight(visual.theme.access.preference),
    defaultAccents,
    flameDark(visual.theme.access.preference),
    ...builtinVisualStyles,
    clientEffectPlugin(
      finderTrouble === "unread" || finderTrouble === "outdated"
        ? losingRuntime(runtimeClient(), finderTrouble === "unread" ? 0 : 1)
        : runtimeClient(),
      "search",
      SessionSearch,
      overlay === "finder" ? { command: "find", file: null } : undefined,
      finderTrouble === "missing" || finderTrouble === "pages"
        ? {
            openSession: async (id) => {
              if (finderTrouble === "pages" && id !== "freight-21") return "opened";
              sessions.byId.delete(id);
              return "missing";
            },
          }
        : undefined,
    ),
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

  useCommandMenuStore.getState().setOpen(overlay === "commands");
}
