import type { VisualAgentState } from "./agentFixtureStates";
import type { Scheme } from "@/lib/appearance";
import { visualFilePage } from "./filePage";
import type { NotificationFeed } from "@/features/notifications/public/notifications";
import type { VisualClient } from "./client";
import { isCancelledError, type Query } from "@tanstack/react-query";
import { queryClient } from "@/lib/queryClient";
import webPackageContent from "../../package.json?raw";
import type { NotificationLevel } from "@/features/notifications/public/types";
import { packageScopedId } from "@/features/plugins/adapters/packages";
import { InstalledComponent } from "@/features/plugins/ui/InstalledComponent";
import { InstalledCustomThemeEditor } from "@/features/plugins/ui/InstalledCustomThemeEditor";
import { FileBrowser } from "../../../../plugins/file-browser/component/component";
import fileBrowserDeclaration from "../../../../plugins/file-browser/package/io.github.tangerg.flame/declaration.json";
import { WorkspaceChangesAction } from "@/features/plugins/ui/WorkspaceChangesAction";
import { Schedules } from "../../../../plugins/schedules/component/component";
import { FileWatch } from "../../../../plugins/filewatch/component/component";
import { ProjectBackground } from "../../../../plugins/project-background/component/component";
import backgroundDeclaration from "../../../../plugins/project-background/package/io.github.tangerg.flame/declaration.json";
import { ACPSessions } from "../../../../plugins/acp/component/component";
import acpDeclaration from "../../../../plugins/acp/package/io.github.tangerg.flame/declaration.json";
import { GitHubReviews } from "../../../../plugins/github/component/component";
import gitHubDeclaration from "../../../../plugins/github/package/io.github.tangerg.flame/declaration.json";
import {
  TerminalView,
  BrowserView,
} from "../../../../plugins/workspace-console/component/component";
import consoleDeclaration from "../../../../plugins/workspace-console/package/io.github.tangerg.flame/declaration.json";
import { Deliverables } from "../../../../plugins/deliverables/component/component";
import documentsDeclaration from "../../../../plugins/deliverables/package/io.github.tangerg.flame/declaration.json";
import { ProjectResearch, WorkInbox } from "../../../../plugins/knowledgebase/component/component";
import researchDeclaration from "../../../../plugins/knowledgebase/package/io.github.tangerg.flame/declaration.json";
import fileWatchDeclaration from "../../../../plugins/filewatch/package/io.github.tangerg.flame/declaration.json";
import { TaskWorktrees } from "../../../../plugins/task-worktrees/component/component";
import taskWorktreesDeclaration from "../../../../plugins/task-worktrees/package/io.github.tangerg.flame/declaration.json";
import { Hooks } from "../../../../plugins/hooks/component/component";
import { Tools } from "../../../../plugins/tools/component/component";
import type {
  ComponentDefinition,
  PluginComponent,
  WorkspaceComponentContext,
} from "@flame/component-sdk";
import brandDeclaration from "../../../../plugins/brand/package/io.github.tangerg.flame/declaration.json";
import mcpDeclaration from "../../../../plugins/mcp/package/io.github.tangerg.flame/declaration.json";
import providersDeclaration from "../../../../plugins/providers/package/io.github.tangerg.flame/declaration.json";
import hooksDeclaration from "../../../../plugins/hooks/package/io.github.tangerg.flame/declaration.json";
import toolsDeclaration from "../../../../plugins/tools/package/io.github.tangerg.flame/declaration.json";
import notificationsDeclaration from "../../../../plugins/notifications/package/io.github.tangerg.flame/declaration.json";
import { NotificationSettings } from "../../../../plugins/notifications/component/component";
import diagnosticsDeclaration from "../../../../plugins/diagnostics/package/io.github.tangerg.flame/declaration.json";
import galleryDeclaration from "../../../../plugins/icon-gallery/package/io.github.tangerg.flame/declaration.json";
import trajectoryDeclaration from "../../../../plugins/trajectory/package/io.github.tangerg.flame/declaration.json";
import diffDeclaration from "../../../../plugins/diff/package/io.github.tangerg.flame/declaration.json";
import usageDeclaration from "../../../../plugins/usage/package/io.github.tangerg.flame/declaration.json";
import usageReportsDeclaration from "../../../../plugins/usagereports/package/io.github.tangerg.flame/declaration.json";
import memoryDeclaration from "../../../../plugins/memory/package/io.github.tangerg.flame/declaration.json";
import schedulesDeclaration from "../../../../plugins/schedules/package/io.github.tangerg.flame/declaration.json";
import skillsDeclaration from "../../../../plugins/skills/package/io.github.tangerg.flame/declaration.json";
import { visualComponentProps } from "./installedComponentProps";
import { visualFileRenderers } from "./visualFileRenderers";
import { Gallery } from "../../../../plugins/icon-gallery/component/component";
import { Diagnostics } from "../../../../plugins/diagnostics/component/component";
import {
  type Source,
  PROBLEM_RECOVERY,
  WIRE_ENUMS,
  type Diff,
  type ComparisonMode,
} from "@flame/runtime-client/wire";
import { Usage } from "../../../../plugins/usage/component/component";
import { Memory } from "../../../../plugins/memory/component/component";
import { createElement, useMemo } from "react";
import { createBrowserHost } from "@/platform/browserHost";
import { WORKSPACE_DOCK_LAUNCHER } from "@/features/workspace/public/navigation";
import { splitFilePath } from "@/lib/path";
import appearanceSettings from "@/features/settings/appearance";
import approvalsSettings from "@/features/approvals/index";
import connectionSettings from "@/features/connection/settings/index";
import { createInstalledPluginLoader, pluginManagementPane } from "@/features/plugins/index";
import {
  WORKSPACE_FILES_CHANGED_KEY,
  WORKSPACE_FOLDERS_KEY,
  WORKSPACE_LIST_FILES_KEY,
  WORKSPACE_READ_FILE_KEY,
  type WorkspaceFileContent,
  type WorkspaceFileEntry,
  type WorkspaceFilePage,
  type WorkspaceFolderSummary,
  type WorkspaceListFilesQuery,
  type WorkspaceReadFileQuery,
} from "@/features/workspace/application/workspaceQueries";
import {
  BRANCH_REVIEW_DIFF,
  reviewDiff,
  branchReviewDiff,
  scaledReview,
  evidenceDiff,
  conflictDiff,
  largeFileDiff,
  ACTIVE_DIFF_FILE,
} from "./diffSnapshot";
import {
  VISUAL_CAPABILITIES,
  VISUAL_COMPONENT_INSTALLATION,
  VISUAL_WORKSPACE_ID,
  VISUAL_WORKSPACE_PATH,
} from "./agentFixtureFacts";
import {
  VISUAL_FILE_WATCH_BINDING,
  VISUAL_MEMORY_BINDING,
  VISUAL_NATIVE_SESSIONS_BINDING,
  VISUAL_PULL_REQUESTS_BINDING,
  VISUAL_CONSOLE_BINDING,
  VISUAL_DOCUMENTS_BINDING,
  VISUAL_RESEARCH_BINDING,
  VISUAL_SCHEDULES_BINDING,
  VISUAL_USAGE_REPORTS_BINDING,
} from "./componentSnapshots";
import { visualTelemetry } from "./diagnosticsSnapshot";
import { visualRecordedTurns } from "./trajectorySnapshot";
import { useTelemetryStore } from "@/lib/observability/stores";
import { Skills } from "../../../../plugins/skills/component/component";
import { createProjectsPlugin } from "@/features/projects";
import { PROJECT_HOME_VIEW } from "@/features/projects/public/projects";
import { fileView } from "@/features/workspace/views";
import { createWorkspaceEventsPlugin } from "@/features/workspace/events";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { contributionsTo } from "@/extensions/kernel";
import { READY_HANDLER } from "@/extensions/lifecycle";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { SETTINGS_PANE } from "@/features/settings/public/panes";
import { settingsGroupForIntent } from "@/features/settings/public/intent";
import { SHORTCUT } from "@/features/command/public/commands";
import { WORKSPACE_VIEW, workspaceViewDestination } from "@/features/workspace/public/views";
import { definePlugin } from "@/extensions/definePlugin";
import type { AnyPlugin } from "dougong";
import { RpcError, type FlameClient } from "@flame/runtime-client";
import { WorkspaceFileFocus } from "@/features/workspace/adapters/contextDockStore";
import {
  RUNTIME_AGENT_SESSION_SNAPSHOTS,
  CALLOUT_MARKDOWN,
  LONG_RESPONSE_MARKDOWN,
  READING_BLOCKS_MARKDOWN,
  VISUAL_SESSION_ID,
} from "./agentSessionSnapshots";
import { installVisualAgentFixture } from "./installVisualAgentFixture";
import { VISUAL_PROJECTS } from "./scheduleSnapshot";
import { loadPluginsForTest } from "@/test/kernel";
import {
  VISUAL_DOCK_WIDTH_RATIO,
  VISUAL_REVIEW_DOCK_WIDTH_RATIO,
  type VisualWorkspaceState,
  type VisualSettingsPane,
  VISUAL_DIRECTORY_PATH,
  VISUAL_DIRECTORY_CHANGED_EVENT,
  type VisualDirectoryState,
} from "./workspaceFixtureStates";

const VIEW_BINDINGS: Readonly<Record<string, Source>> = {
  memory: VISUAL_MEMORY_BINDING,
  schedules: VISUAL_SCHEDULES_BINDING,
  "usage-reports": VISUAL_USAGE_REPORTS_BINDING,
  filewatch: VISUAL_FILE_WATCH_BINDING,
  "github-reviews": VISUAL_PULL_REQUESTS_BINDING,
  "project-research": VISUAL_RESEARCH_BINDING,
  "work-inbox": VISUAL_RESEARCH_BINDING,
  terminal: VISUAL_CONSOLE_BINDING,
  browser: VISUAL_CONSOLE_BINDING,
  deliverables: VISUAL_DOCUMENTS_BINDING,
  "acp-sessions": VISUAL_NATIVE_SESSIONS_BINDING,
};

// A view finds its own target under the ID the product would give it.
const viewId = (componentId: string) =>
  packageScopedId(
    VIEW_BINDINGS[componentId]?.installationId ?? VISUAL_COMPONENT_INSTALLATION,
    componentId,
  );

// A view of a Project takes the main column and says which Project it shows.
const PROJECT_VIEW_BY_STATE: Partial<Record<VisualWorkspaceState, string>> = {
  "project-home": PROJECT_HOME_VIEW,
  "project-background": viewId("background"),
  "project-reviews": viewId("github-reviews"),
  "project-research": viewId("project-research"),
};

const DOCK_VIEW_BY_STATE: Partial<Record<VisualWorkspaceState, string>> = {
  "dock-light": "file",
  "dock-review": viewId("diff"),
  "dock-diff-evidence": viewId("diff"),
  "dock-diff-conflict": viewId("diff"),
  "dock-diff-large": viewId("diff"),
  "dock-empty": viewId("diff"),
  "dock-loading": viewId("diff"),
  "dock-error": viewId("diff"),
  "dock-trajectory": viewId("trajectory"),
  "dock-runs": viewId("trajectory"),
  "dock-subagents": "subagents",
  "dock-diagnostics": viewId("diagnostics"),
  "dock-diagnostics-recorded": viewId("diagnostics"),
  "dock-files": viewId("files"),
  "dock-skills": viewId("skills"),
  "dock-skills-catalog": viewId("skills"),
  "dock-agent-memory": viewId("memory"),
  "dock-agent-memory-recorded": viewId("memory"),
  "dock-schedules": viewId("schedules"),
  "dock-schedules-models": viewId("schedules"),
  "dock-work-inbox": viewId("work-inbox"),
  "dock-terminal": viewId("terminal"),
  "dock-browser": viewId("browser"),
  "dock-documents": viewId("deliverables"),
  "dock-acp": viewId("acp-sessions"),
  "dock-file-watch": viewId("filewatch"),
  "dock-worktrees": viewId("tasks"),
  "dock-usage": viewId("usage"),
  "dock-usage-reports": viewId("usage-reports"),
  "dock-feature-off": viewId("skills"),
  "dock-file": "file",
  "dock-file-error": "file",
  "dock-file-unsupported": "file",
};

const Brand = Object.values(
  import.meta.glob<{ Brand: PluginComponent }>(
    "../../../../plugins/brand/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.Brand;
const CustomThemeEditor = Object.values(
  import.meta.glob<{ CustomThemeEditor: PluginComponent }>(
    "../../../../plugins/custom-theme-editor/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.CustomThemeEditor;
const Providers = Object.values(
  import.meta.glob<{ Providers: ComponentDefinition }>(
    "../../../../plugins/providers/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.Providers;
const MCPServers = Object.values(
  import.meta.glob<{ MCPServers: ComponentDefinition }>(
    "../../../../plugins/mcp/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.MCPServers;
const { WorktreeChanges, WorkspaceDiff } = Object.values(
  import.meta.glob<typeof import("../../../../plugins/diff/component/component")>(
    "../../../../plugins/diff/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!;
const Trajectory = Object.values(
  import.meta.glob<{ Trajectory: PluginComponent }>(
    "../../../../plugins/trajectory/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.Trajectory;
const UsageReports = Object.values(
  import.meta.glob<{ UsageReports: PluginComponent }>(
    "../../../../plugins/usagereports/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.UsageReports;
const RESIZER_CONTENT = [
  "const onKeyDown = useCallback((event: React.KeyboardEvent<HTMLDivElement>) => {",
  '  if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;',
  "  const row = railRef.current?.parentElement;",
  "  if (!row) return;",
  "  const currentWidth = readDockWidth(row);",
  "  const nextWidth = clampDockWidth(currentWidth + delta, row.clientWidth);",
  "  row.style.setProperty(DOCK_WIDTH_PROPERTY, `${nextWidth}px`);",
  "}, [setWidth]);",
].join("\n");

const README_CONTENT = [
  "---",
  "title: Workspace notes",
  "owners: [runtime, web]",
  "---",
  "",
  '<h1 align="center">Workspace notes</h1>',
  "",
  '<p align="center">',
  '  <img alt="How a run moves through the workspace" src="https://example.com/images/run.png" width="640">',
  "</p>",
  "",
  "[![Checks](https://example.com/badges/checks.svg)](https://example.com/checks) [![License](https://example.com/badges/license.svg)](LICENSE)",
  "",
  "Keep the application boundary clear. **Runtime owns execution**; the interface presents the recorded work.[^1]",
  "",
  "- [Review checklist](#review-checklist)",
  "- [Verification](#verification)",
  "- [What changed before](docs/history.md)",
  "",
  "## Review checklist",
  "",
  "- Inspect the riskiest change first.",
  "- Verify the public contract and its callers.",
  "- Keep every fact with one owner.",
  "",
  "> Preserve the original evidence when investigating a failure.",
  "",
  "### Verification",
  "",
  "Run `npm run check` before reviewing the visual changes. Press <kbd>⌘</kbd> <kbd>R</kbd> to load them again.",
  "",
  "```ts title=outcome.ts",
  'const outcome = "recorded";',
  "```",
  "",
  "| Surface | Check |",
  "| --- | --- |",
  "| Memory | Review and edit |",
  "| Schedules | Create and inspect |",
  "",
  "<details>",
  "<summary>Where the evidence is kept</summary>",
  "",
  "Each run keeps its own folder. The guide on [reading a trajectory](https://example.com/guides/trajectory) says what is in it.",
  "",
  "1. Open the run.",
  "2. Compare it with the one before.",
  "",
  "</details>",
  "",
  "[^1]: An interface that decides for itself soon disagrees with what was recorded.",
].join("\n");

const LONG_FILE_PATH = "long.txt";
const LONG_FILE_CONTENT = Array.from(
  { length: 360 },
  (_, index) => `Source line ${String(index + 1).padStart(3, "0")} in the workspace file.`,
).join("\n");
const visualFileContents = new Map([
  [ACTIVE_DIFF_FILE, RESIZER_CONTENT],
  ["go.mod", "module example.com/visual\n"],
  ["empty.txt", ""],
  ["apps/web/package.json", webPackageContent],
  ["README.md", README_CONTENT],
  ["reading-guide.md", LONG_RESPONSE_MARKDOWN],
  ["reading-blocks.md", READING_BLOCKS_MARKDOWN],
  ["reading-callouts.md", CALLOUT_MARKDOWN],
  [LONG_FILE_PATH, LONG_FILE_CONTENT],
]);

function visualFileText(path: string): string {
  const content = visualFileContents.get(path);
  if (content !== undefined) return content;
  throw new RpcError({
    code: "workspace_unavailable",
    recovery: PROBLEM_RECOVERY.workspace_unavailable,
    message: `Visual workspace file is missing: ${path}`,
  });
}

function visualFileEntry(path: string): WorkspaceFileEntry {
  return {
    path,
    name: splitFilePath(path).name,
    kind: "file",
  };
}

async function visualFile(path: string, relativePath: string): Promise<WorkspaceFileContent> {
  const content = visualFileText(relativePath);
  const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(content));
  const sha256 = Array.from(new Uint8Array(hash), (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
  return {
    source: { workspaceId: VISUAL_WORKSPACE_ID, path: relativePath, version: sha256 },
    version: { path, sha256 },
    content,
    startLine: 1,
    endLine: content.split("\n").length,
    moreAfter: false,
  };
}

const UNSUPPORTED_IMAGE: WorkspaceFileEntry = {
  path: "review-image.png",
  name: "review-image.png",
  kind: "file",
};

function publishedComponent(
  declaration: {
    readonly components: readonly {
      readonly id: string;
      readonly title: string;
      readonly scope: string;
      readonly placement: string;
      readonly material?: string;
      readonly targetView?: string;
      readonly localizedTitles?: Readonly<Record<string, string>>;
    }[];
  },
  id: string,
) {
  const entry = declaration.components.find((component) => component.id === id);
  if (!entry) throw new Error(`published declaration has no component "${id}"`);
  return entry;
}

function pending<T>(signal?: AbortSignal): Promise<T> {
  signal?.throwIfAborted();
  return new Promise<T>((_, reject) => {
    signal?.addEventListener("abort", () => reject(signal.reason), { once: true });
  });
}

type DirectoryPhase = "initial" | "accepted" | "notified" | "failed";

// The recorded listing for each directory state, or undefined for the plain listing.
function visualDirectoryState(
  directoryState: VisualDirectoryState,
  phase: DirectoryPhase,
  request: WorkspaceListFilesQuery,
  signal: AbortSignal | undefined,
): WorkspaceFilePage | Promise<WorkspaceFilePage> | undefined {
  if (directoryState === "loading") return pending<never>(signal);
  if (directoryState === "empty") return visualFilePage([]);
  if (directoryState === "budget" && !request.cursor) {
    return { items: [], next: "apps-budget", budgetExhausted: true };
  }
  if (directoryState === "paged") return pagedDirectory(request.cursor);
  if (
    (directoryState === "error" && phase === "initial") ||
    (directoryState === "refresh-error" && phase === "notified")
  ) {
    throw new Error("Visual fixture could not list apps");
  }
  return undefined;
}

function pagedDirectory(cursor: string | undefined) {
  const start = cursor ? 101 : 1;
  const count = cursor ? 20 : 100;
  return {
    items: Array.from({ length: count }, (_, index): WorkspaceFileEntry => {
      const name = `page-${String(start + index).padStart(3, "0")}.txt`;
      return { name, path: `${VISUAL_DIRECTORY_PATH}/${name}`, kind: "file" };
    }),
    ...(cursor ? {} : { next: "apps-next" }),
    budgetExhausted: false,
  };
}

// A base comparison reads the recorded branch review unless a scaled or
// focused review replaces it, which keeps its own files under the branch baseline.
function reviewComparison(
  input: { mode: ComparisonMode },
  reviewFiles: number | undefined,
  reviewPath: string | undefined,
) {
  const selection = { firstPath: reviewPath };
  const captured =
    reviewFiles === undefined ? reviewDiff(selection) : scaledReview(reviewFiles, selection);
  if (input.mode !== "base") return captured;
  return reviewFiles === undefined && !reviewPath
    ? branchReviewDiff()
    : { ...captured, comparison: BRANCH_REVIEW_DIFF.comparison };
}

function visualWorkspaceEntry<Resources extends "files" | "changes">(
  Entry: PluginComponent<unknown, unknown, WorkspaceComponentContext<Resources>>,
): PluginComponent {
  return function VisualWorkspaceEntry({ context, ...props }) {
    const { workspace } = context;
    if (!workspace) return null;
    return createElement(Entry, { ...props, context: { ...context, workspace } });
  };
}

function visualTaskEntry(
  Entry: PluginComponent<
    unknown,
    unknown,
    WorkspaceComponentContext<"repositories" | "tasks" | "taskSessions">
  >,
): PluginComponent {
  return function VisualTaskEntry({ context, ...props }) {
    const captured = useMemo(
      () =>
        context.workspace && {
          ...context,
          workspace: context.workspace,
          openTaskSession: async (workspaceId: string, id: string) => {
            const page = await context.runtime.sessions.list(
              { workspaceId, idPrefix: id, limit: 1 },
              context.signal,
            );
            return page.items[0]?.session.id === id ? ("opened" as const) : ("missing" as const);
          },
        },
      [context],
    );
    return captured ? createElement(Entry, { ...props, context: captured }) : null;
  };
}

function visualEntry<Context>(
  definition: ComponentDefinition<unknown, unknown, Context>,
  sources: ReturnType<typeof visualComponentProps>,
) {
  return definition.create({
    runtimeIdentity: sources.process,
    component: sources.component,
    signal: sources.resources,
  });
}

function workspaceDataPlugin(
  readDiff: (signal?: AbortSignal) => Promise<Diff>,
  runtimeClient: () => FlameClient,
  state: VisualWorkspaceState,
  directoryState?: VisualDirectoryState,
): AnyPlugin {
  return definePlugin({
    name: "flame.visual.workspace-data",
    setup(ctx) {
      const editor = visualComponentProps(
        runtimeClient(),
        ctx.contributions,
        "custom-theme-editor",
      );
      contributeLayout(ctx.contributions, "settings.appearance.customColors", {
        id: "custom-theme-editor",
        component: () =>
          createElement(InstalledCustomThemeEditor, {
            ...editor,
            entry: CustomThemeEditor,
            placement: "customThemeEditor",
          }),
      });
      const brandLifetime = ctx.contributions.child("visual-brand");
      const brandSources = visualComponentProps(runtimeClient(), brandLifetime, "brand");
      const saveBrandFile = createBrowserHost().saveFile;
      const brandPane = publishedComponent(brandDeclaration, "brand");
      brandLifetime.add(SETTINGS_PANE, {
        id: "brand",
        label: { text: brandPane.title },
        localizedTitles: brandPane.localizedTitles,
        keywords: [{ text: brandPane.title }, { text: brandPane.id }],
        group: settingsGroupForIntent(undefined),
        component: () =>
          createElement(InstalledComponent, {
            ...brandSources,
            scope: "client",
            entry: Brand,
            saveFile: saveBrandFile,
          }),
      });
      const providersLifetime = ctx.contributions.child("visual-providers");
      const providersSources = visualComponentProps(
        runtimeClient(),
        providersLifetime,
        "providers",
      );
      const ProviderSettings = visualEntry(Providers, providersSources);
      const providersPane = publishedComponent(providersDeclaration, "settings");
      providersLifetime.add(SETTINGS_PANE, {
        id: "providers",
        label: { text: providersPane.title },
        localizedTitles: providersPane.localizedTitles,
        keywords: [{ text: providersPane.title }, { text: providersPane.id }],
        material: "providers",
        intent: "model-providers",
        group: settingsGroupForIntent("model-providers"),
        component: () =>
          createElement(InstalledComponent, {
            ...providersSources,
            scope: "client",
            entry: ProviderSettings,
          }),
      });
      const mcpLifetime = ctx.contributions.child("visual-mcp");
      const mcpSources = visualComponentProps(runtimeClient(), mcpLifetime, "mcp");
      const MCPSettingsView = visualEntry(MCPServers, mcpSources);
      const mcpPane = publishedComponent(mcpDeclaration, "settings");
      mcpLifetime.add(SETTINGS_PANE, {
        id: "mcp-servers",
        label: { text: mcpPane.title },
        localizedTitles: mcpPane.localizedTitles,
        keywords: [{ text: mcpPane.title }, { text: mcpPane.id }],
        intent: "mcp-servers",
        group: settingsGroupForIntent("mcp-servers"),
        component: () =>
          createElement(InstalledComponent, {
            ...mcpSources,
            scope: "client",
            entry: MCPSettingsView,
          }),
      });
      const toolsLifetime = ctx.contributions.child("visual-tools");
      const toolsSources = visualComponentProps(runtimeClient(), toolsLifetime, "tools");
      const toolsPane = publishedComponent(toolsDeclaration, "settings");
      toolsLifetime.add(SETTINGS_PANE, {
        id: "tools",
        label: { text: toolsPane.title },
        localizedTitles: toolsPane.localizedTitles,
        keywords: [{ text: toolsPane.title }, { text: toolsPane.id }],
        intent: "tools",
        group: settingsGroupForIntent("tools"),
        component: () =>
          createElement(InstalledComponent, { ...toolsSources, scope: "client", entry: Tools }),
      });
      const hooksLifetime = ctx.contributions.child("visual-hooks");
      const hooksSources = visualComponentProps(runtimeClient(), hooksLifetime, "hooks");
      const hooksPane = publishedComponent(hooksDeclaration, "settings");
      hooksLifetime.add(SETTINGS_PANE, {
        id: "hooks",
        label: { text: hooksPane.title },
        localizedTitles: hooksPane.localizedTitles,
        keywords: [{ text: hooksPane.title }, { text: hooksPane.id }],
        group: settingsGroupForIntent(undefined),
        component: () =>
          createElement(InstalledComponent, { ...hooksSources, scope: "client", entry: Hooks }),
      });
      const notificationsLifetime = ctx.contributions.child("visual-notifications");
      const notificationsSources = visualComponentProps(
        runtimeClient(),
        notificationsLifetime,
        "notifications",
      );
      const notificationsPane = publishedComponent(
        notificationsDeclaration,
        "notification-settings",
      );
      notificationsLifetime.add(SETTINGS_PANE, {
        id: "notifications",
        label: { text: notificationsPane.title },
        localizedTitles: notificationsPane.localizedTitles,
        keywords: [{ text: notificationsPane.title }, { text: notificationsPane.id }],
        material: "notifications",
        intent: "notifications",
        group: settingsGroupForIntent("notifications"),
        component: () =>
          createElement(InstalledComponent, {
            ...notificationsSources,
            scope: "installation",
            entry: NotificationSettings,
          }),
      });
      function addView(
        declaration: Parameters<typeof publishedComponent>[0],
        id: string,
        create: (sources: ReturnType<typeof visualComponentProps>) => PluginComponent,
      ) {
        const view = publishedComponent(declaration, id);
        const scope = WIRE_ENUMS.ComponentScope.find((value) => value === view.scope);
        const placement = WIRE_ENUMS.ComponentPlacement.find((value) => value === view.placement);
        if (!scope || (placement !== "workspaceView" && placement !== "projectView")) {
          throw new Error(`Invalid workspace fixture view: ${id}`);
        }
        const lifetime = ctx.contributions.child(`visual-${id}`);
        const sources = visualComponentProps(runtimeClient(), lifetime, id, VIEW_BINDINGS[id]);
        const entry = create(sources);
        lifetime.add(WORKSPACE_VIEW, {
          id: viewId(id),
          release: {
            installationId: sources.component.installationId,
            release: sources.component.release,
          },
          title: { text: view.title },
          localizedTitles: view.localizedTitles,
          ...workspaceViewDestination({ placement, scope, material: view.material }),
          component: () =>
            createElement(InstalledComponent, { ...sources, scope, placement, entry }),
        });
        return lifetime;
      }

      addView(diagnosticsDeclaration, "diagnostics", () => Diagnostics);
      addView(galleryDeclaration, "icon-gallery", () => Gallery);
      addView(trajectoryDeclaration, "trajectory", () => Trajectory);
      addView(fileBrowserDeclaration, "files", () =>
        visualWorkspaceEntry<"files" | "changes">(FileBrowser),
      );
      const diffLifetime = addView(diffDeclaration, "diff", (sources) =>
        visualWorkspaceEntry(visualEntry(WorkspaceDiff, sources)),
      );
      const action = publishedComponent(diffDeclaration, "worktree-changes");
      if (!action.targetView) throw new Error("The changes action requires its workspace view");
      const targetView = viewId(action.targetView);
      const worktreeSources = visualComponentProps(runtimeClient(), diffLifetime, action.id);
      const ChangesAction = visualWorkspaceEntry(visualEntry(WorktreeChanges, worktreeSources));
      contributeLayout(diffLifetime, "chat.header.meta", {
        id: "visual-worktree-changes",
        component: () =>
          createElement(WorkspaceChangesAction, {
            ...worktreeSources,
            targetView,
            entry: ChangesAction,
          }),
      });
      addView(usageDeclaration, "usage", () => Usage);
      addView(usageReportsDeclaration, "usage-reports", () => UsageReports);
      addView(memoryDeclaration, "memory", () => Memory);
      addView(schedulesDeclaration, "schedules", () => Schedules);
      addView(skillsDeclaration, "skills", () => Skills);
      addView(fileWatchDeclaration, "filewatch", () => FileWatch);
      addView(gitHubDeclaration, "github-reviews", () => GitHubReviews);
      addView(researchDeclaration, "project-research", () => ProjectResearch);
      addView(researchDeclaration, "work-inbox", () => WorkInbox);
      addView(consoleDeclaration, "terminal", () => TerminalView);
      addView(consoleDeclaration, "browser", () => BrowserView);
      addView(documentsDeclaration, "deliverables", () => Deliverables);
      addView(acpDeclaration, "acp-sessions", () => ACPSessions);
      addView(backgroundDeclaration, "background", () => ProjectBackground);
      addView(taskWorktreesDeclaration, "tasks", (sources) =>
        visualTaskEntry(visualEntry(TaskWorktrees, sources)),
      );

      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_FOLDERS_KEY,
        fetcher: async (): Promise<WorkspaceFolderSummary[]> => [
          {
            id: VISUAL_WORKSPACE_ID,
            path: VISUAL_WORKSPACE_PATH,
            name: "scope",
            sessionCount: 1,
          },
        ],
      });
      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_FILES_CHANGED_KEY,
        fetcher: async (_, signal) => {
          const diff = await readDiff(signal);
          return diff.files?.map(({ change }) => change) ?? [];
        },
      });
      let directoryPhase: DirectoryPhase = "initial";
      let directoryQuery: Query | undefined;
      if (directoryState === "refresh-error") {
        const notify = () => {
          if (directoryPhase === "accepted") directoryPhase = "notified";
        };
        // Arm before the entry's bubble listener publishes the fixed Runtime notification.
        window.addEventListener(VISUAL_DIRECTORY_CHANGED_EVENT, notify, true);
        ctx.lifetime.defer(() =>
          window.removeEventListener(VISUAL_DIRECTORY_CHANGED_EVENT, notify, true),
        );
      }
      if (directoryState !== undefined) {
        ctx.lifetime.defer(
          queryClient.getQueryCache().subscribe((event) => {
            if (
              event.type !== "updated" ||
              event.query !== directoryQuery ||
              event.query.state.fetchStatus !== "idle"
            ) {
              return;
            }
            if (
              event.action.type === "success" &&
              !event.action.manual &&
              directoryPhase !== "notified"
            ) {
              directoryPhase = "accepted";
            } else if (
              event.action.type === "error" &&
              !isCancelledError(event.action.error) &&
              event.query.state.status === "error"
            ) {
              directoryPhase = "failed";
            }
          }),
        );
      }
      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_LIST_FILES_KEY,
        fetcher: async (params, signal) => {
          const request = params as WorkspaceListFilesQuery | undefined;
          if (request?.path === VISUAL_DIRECTORY_PATH) {
            if (
              directoryState !== undefined &&
              request.cwd === VISUAL_WORKSPACE_PATH &&
              request.recursive !== true
            ) {
              directoryQuery = queryClient.getQueryCache().find({
                queryKey: [WORKSPACE_LIST_FILES_KEY, { ...request, cursor: undefined }, "pages"],
                exact: true,
              });
              const page = visualDirectoryState(directoryState, directoryPhase, request, signal);
              if (page) return page;
            }
            return visualFilePage([visualFileEntry(ACTIVE_DIFF_FILE)]);
          }
          return visualFilePage([
            { path: VISUAL_DIRECTORY_PATH, name: VISUAL_DIRECTORY_PATH, kind: "directory" },
            visualFileEntry("go.mod"),
            visualFileEntry("README.md"),
            ...(state === "dock-files" ? [visualFileEntry(LONG_FILE_PATH)] : []),
            visualFileEntry("reading-guide.md"),
            visualFileEntry("reading-blocks.md"),
            visualFileEntry("reading-callouts.md"),
            ...(state === "dock-file-unsupported" ? [UNSUPPORTED_IMAGE] : []),
          ] satisfies WorkspaceFileEntry[]);
        },
      });

      ctx.contributions.add(DATA_PROVIDER, {
        key: WORKSPACE_READ_FILE_KEY,
        fetcher: async (params): Promise<WorkspaceFileContent> => {
          const request = params as WorkspaceReadFileQuery;
          const prefix = (request.cwd ?? VISUAL_WORKSPACE_PATH) + "/";
          const fullPath = request.path.startsWith("/") ? request.path : prefix + request.path;
          const path = fullPath.startsWith(prefix) ? fullPath.slice(prefix.length) : fullPath;
          if (state === "dock-file-error" && path === "README.md") {
            throw new Error("visual fixture could not read README.md");
          }
          if (state === "dock-file-unsupported" && path === UNSUPPORTED_IMAGE.path) {
            throw new RpcError({
              code: "media_unsupported",
              recovery: PROBLEM_RECOVERY.media_unsupported,
              message: "visual fixture cannot preview this image",
            });
          }
          return visualFile(fullPath, path);
        },
      });
    },
  });
}

function createVisualNotifier(messages: NotificationFeed) {
  return definePlugin({
    name: "flame.visual.notifier",
    setup(ctx) {
      const host = window as unknown as {
        flameVisualNotify?: (message: string, level: NotificationLevel) => void;
      };
      host.flameVisualNotify = (message, level) =>
        messages.notify(level, message, { source: ctx.metadata.pluginName });
      ctx.lifetime.defer(() => delete host.flameVisualNotify);
    },
  });
}

const visualShortcuts = definePlugin({
  name: "flame.visual.shortcuts",
  setup(ctx) {
    ctx.contributions.add(SHORTCUT, {
      key: "Mod+N",
      description: "sidebar.action.newSession",
      handler: () => undefined,
    });
  },
});

async function loadVisualPlugins(plugins: readonly AnyPlugin[]): Promise<void> {
  // The fixture starts its kernel before it installs the workspace scene plugins.
  const ready = contributionsTo(READY_HANDLER);
  const existing = new Set(ready.get());
  await loadPluginsForTest(...plugins);
  for (const row of ready.get()) {
    if (!existing.has(row)) row.value();
  }
}

const OPENED_BY_ITS_OWN_STATE = new Set([
  "subagents",
  viewId("diagnostics"),
  viewId("memory"),
  viewId("usage"),
  viewId("usage-reports"),
  viewId("schedules"),
  viewId("skills"),
  viewId("tasks"),
  viewId("work-inbox"),
  viewId("terminal"),
  viewId("browser"),
  viewId("deliverables"),
  viewId("filewatch"),
]);

const FULL_VIEW_ID = "file";

export interface VisualWorkspaceConfig {
  sidebarOpen: boolean;
  pane?: VisualSettingsPane;
  fullViewId?: string;
  /** What the view that the state opens shows. */
  target?: string;
  directoryState?: VisualDirectoryState;
}

export function visualWorkspaceRuntime(
  state: VisualWorkspaceState,
  requestedAgentState?: VisualAgentState,
  reviewFiles?: number,
  reviewPath?: string,
) {
  const agentState =
    requestedAgentState ??
    (state === "dock-light"
      ? "running"
      : state === "dock-runs" || state === "dock-subagents"
        ? "delegated"
        : state === "dock-trajectory"
          ? "tool-shells"
          : "idle");
  const snapshot =
    state === "dock-trajectory" && !requestedAgentState
      ? visualRecordedTurns()
      : structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS[agentState]);
  if (state === "project-home") {
    snapshot.projectSession = {
      projectId: VISUAL_PROJECTS[0]!.id,
      title:
        agentState === "question"
          ? "Check the usage report before release"
          : "Check weekly spending by model",
    };
  }
  const capabilities =
    state === "dock-feature-off"
      ? { ...VISUAL_CAPABILITIES, features: ["git"] }
      : VISUAL_CAPABILITIES;
  let branchEvidenceReads = 0;
  const readDiff = async (signal?: AbortSignal, mode: ComparisonMode = "all"): Promise<Diff> => {
    if (state === "dock-loading") return pending<Diff>(signal);
    if (state === "dock-error") throw new Error("Visual fixture could not load the workspace diff");
    if (state === "dock-diff-evidence") {
      if (mode === "base") branchEvidenceReads++;
      return evidenceDiff(undefined, mode, branchEvidenceReads > 1);
    }
    if (state === "dock-diff-conflict") return conflictDiff();
    if (state === "dock-diff-large") return largeFileDiff();
    const comparison = reviewComparison({ mode }, reviewFiles, reviewPath);
    return state === "dock-empty" ? { ...comparison, files: [] } : comparison;
  };
  return { agentState, snapshot, capabilities, readDiff };
}

// Each workspace state opens the file its scenario reads, or none.
function visualFileViewer(state: VisualWorkspaceState) {
  if (state === "dock-files" || state === "dock-launcher") return null;
  if (state === "dock-file-error") return { path: "README.md", line: 0 };
  if (state === "dock-file-unsupported") return { path: UNSUPPORTED_IMAGE.path, line: 0 };
  return { path: ACTIVE_DIFF_FILE, line: 6 };
}

// The review scenario gives the dock its wider share; the launcher keeps the default layout.
function visualDockLayout(state: VisualWorkspaceState) {
  if (state === "dock-launcher") return null;
  const dock = state === "dock-review" ? VISUAL_REVIEW_DOCK_WIDTH_RATIO : VISUAL_DOCK_WIDTH_RATIO;
  return { dock: dock * 100, conversation: (1 - dock) * 100 };
}

export async function installVisualWorkspaceFixture(
  visual: VisualClient,
  runtimeClient: () => FlameClient,
  state: VisualWorkspaceState,
  theme: Scheme,
  { agentState, snapshot, capabilities, readDiff }: ReturnType<typeof visualWorkspaceRuntime>,
  {
    sidebarOpen,
    pane = "appearance",
    fullViewId = FULL_VIEW_ID,
    target,
    directoryState,
  }: VisualWorkspaceConfig,
): Promise<void> {
  if (state === "dock-diagnostics-recorded") {
    const { spans, metrics, logs } = visualTelemetry();
    useTelemetryStore.setState({
      spans,
      logs,
      metrics: Object.fromEntries(metrics.map((row) => [row.id, row])),
    });
  }

  await installVisualAgentFixture(
    visual,
    runtimeClient,
    agentState,
    undefined,
    snapshot,
    capabilities,
  );

  // The fixture publishes its own session view, including on the first catalog refresh.
  visual.agent.projection.store.getState().setSynchronize(VISUAL_SESSION_ID, async () => false);

  const dockViewId =
    state === "dock-launcher"
      ? WORKSPACE_DOCK_LAUNCHER
      : (DOCK_VIEW_BY_STATE[state] ?? viewId("diff"));
  const fileViewer = visualFileViewer(state);
  visual.workspace.dock.store.setState({
    activeSessionScopeId: VISUAL_SESSION_ID,
    inactiveSessions: new Map(),
    dockTabs:
      state === "dock-launcher"
        ? []
        : [
            ...(OPENED_BY_ITS_OWN_STATE.has(dockViewId) ? [dockViewId] : []),
            viewId("files"),
            ...(fileViewer ? ["file"] : []),
            viewId("diff"),
            viewId("trajectory"),
          ].map((viewId) => ({ viewId })),
    lastViewId: state === "dock-launcher" ? null : dockViewId,
    fileFocus: WorkspaceFileFocus.empty().moveTo(ACTIVE_DIFF_FILE),
    fileReaders: new Map(),
    memory: { expandedDirs: [], lastFilePath: null },
    expandedToolIds: new Set(),
  });
  // The viewer owner also records the path and parent folders used when returning to the tree.
  visual.workspace.dock.store
    .getState()
    .setFileViewer("file", fileViewer && { intent: fileViewer, place: {} });
  const projectView = PROJECT_VIEW_BY_STATE[state];
  const viewTarget = target ?? (projectView ? VISUAL_PROJECTS[0]!.id : null);
  if (projectView === PROJECT_HOME_VIEW && viewTarget) visual.projects.access.home.show(viewTarget);
  visual.navigation.go({
    session: VISUAL_SESSION_ID,
    dock: projectView ? null : dockViewId,
    view:
      projectView ??
      (state === "settings" ? "settings" : state === "full-view" ? fullViewId : null),
    target: projectView === PROJECT_HOME_VIEW ? null : viewTarget,
    settings: state === "settings" ? pane : null,
  });
  visual.theme.store.setState({ theme, visualStyle: "flame" });
  visual.workspace.layout.setState({
    sidebarCollapsed: !sidebarOpen,
    sidebarLayout: null,
    dockLayout: visualDockLayout(state),
  });

  await loadVisualPlugins([
    fileView,
    ...(projectView === PROJECT_HOME_VIEW ? [createProjectsPlugin(runtimeClient)] : []),
    appearanceSettings,
    approvalsSettings,
    connectionSettings,
    createInstalledPluginLoader(visual.installedPlugins),
    pluginManagementPane,
    createVisualNotifier(visual.messages),
    visualShortcuts,
    workspaceDataPlugin(readDiff, runtimeClient, state, directoryState),
    createWorkspaceEventsPlugin(visual.agent.access, visual.runtime.capabilities, runtimeClient),
    visualFileRenderers(runtimeClient),
  ]);

  const root = document.documentElement;
  root.dataset.visualDockWidthCommits = "0";

  visual.workspace.layout.subscribe((next, previous) => {
    if (next.dockLayout === previous.dockLayout) return;
    root.dataset.visualDockWidthCommits = String(
      Number(root.dataset.visualDockWidthCommits ?? "0") + 1,
    );
  });
}
