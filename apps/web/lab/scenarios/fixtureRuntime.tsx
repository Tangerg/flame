import { isVisualAgentState } from "./agentFixtureStates";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { WindowNotifications } from "@/features/notifications/toaster/window";
import { bindClientPageLifecycle } from "@/app/pageLifecycle";
import { installMarkdownCopy } from "@/features/chat/message/ui/markdown/markdownSelectionCopy";
import { createVisualClient } from "./client";
import { disposeOnHmr } from "@/lib/hmr";
import { createFlameClient, type FlameClient } from "@flame/runtime-client";
import {
  VISUAL_CAPABILITIES,
  VISUAL_FILE_MENTION_DRAFT,
  type VisualFileListState,
} from "./agentFixtureFacts";
import { type ServerCapabilities, type Diff } from "@flame/runtime-client/wire";
import type { VisualShellSessions } from "./installVisualShellFixture";
import { createVisualRuntimeTransport } from "./createVisualRuntimeTransport";
import { isVisualFileWatchState } from "./fileWatchSnapshot";
import { isVisualArchiveState } from "./usageReportArchive";
import { isVisualScheduleCommand } from "./scheduleSnapshot";
import { isVisualPullRequestState } from "./pullRequestArchive";
import { isVisualResearchState } from "./researchArchive";
import { isVisualDocumentState, REPORT_TARGET } from "./documentArchive";
import { isVisualNativeSessionState } from "./nativeSessionArchive";
import { LONG_MODEL_FACTS, SCROLLING_MODEL_FACTS } from "./runtimeSnapshots";
import { isVisualBackgroundState } from "./backgroundArchive";
import { isVisualHookState } from "./hookArchive";
import { isVisualMcpState } from "./mcpArchive";
import { isVisualToolState } from "./toolArchive";
import { isVisualPluginState } from "./pluginArchive";
import { isVisualProviderState } from "./providerArchive";
import { isVisualSkillState } from "./skillArchive";
import { isVisualMemoryState } from "./memoryArchive";
import { definePlugin } from "@/extensions/definePlugin";
import { createRoot } from "react-dom/client";
import { type ReactNode } from "react";
import { FIXTURE_DEFAULT_LOCALE, fixtureColors, fixtureTheme } from "../selection";
import { ApplicationSurface } from "@/app/ApplicationSurface";
import "@flame/ui/styles.css";
import { LOCALE } from "@/features/i18n/public/extensionPoints";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { selectLocale } from "@/features/i18n/application/localeSelection";
import { uiTypeLadderCssVariables } from "@/features/theme/kit/typeLadder";
import { APP_LAYOUTS, STREAM_REVEALS, UI_DENSITY_MODES } from "@/features/theme/kit/appearance";
import { VisualFoundationFixture } from "./VisualFoundationFixture";
import {
  RUNTIME_AGENT_SESSION_SNAPSHOTS,
  type RuntimeAgentSessionSnapshot,
  arrivingApprovalSnapshot,
  delegatedApprovalSnapshot,
} from "./agentSessionSnapshots";
import {
  VISUAL_WORK_INDEX_STATES,
  isVisualFinderTrouble,
  isVisualShellOverlay,
  type VisualShellOverlay,
  type VisualWorkIndexState,
} from "./shellFixtureStates";
import {
  isVisualSettingsPane,
  isVisualWorkspaceState,
  isVisualDirectoryState,
  VISUAL_DIRECTORY_CHANGED_EVENT,
  type VisualSettingsPane,
  type VisualWorkspaceState,
} from "./workspaceFixtureStates";
import "@/styles/markdown.css";
import "@/styles/overlays.css";
import "@/styles/globals.css";
import { loadPluginsForTest } from "@/test/kernel";
import { VISUAL_NOW } from "./agentFixtureFacts";
import { fixtureMotionScale } from "./motion";
import { installFixtureClock } from "./fixtureClock";

const container = document.getElementById("root");
if (!container) throw new Error("Visual fixture root element is missing");
const root = createRoot(container);

// The fixture page selects its scenario from the URL; unknown values fall back
// to each scenario's default state.
function fixtureSelection(query: URLSearchParams) {
  const requestedFileListState = query.get("file-list");
  const fileListState: VisualFileListState | undefined =
    requestedFileListState === "error" || requestedFileListState === "loading"
      ? requestedFileListState
      : undefined;
  const requestedDirectoryState = query.get("directory-state");
  const directoryState = isVisualDirectoryState(requestedDirectoryState)
    ? requestedDirectoryState
    : undefined;

  const sidebarOpen = query.get("sidebar") !== "collapsed";

  const requestedPane = query.get("pane");

  const settingsPane: VisualSettingsPane = isVisualSettingsPane(requestedPane)
    ? requestedPane
    : "appearance";

  const requestedOverlay = query.get("overlay");

  const shellOverlay: VisualShellOverlay | null = isVisualShellOverlay(requestedOverlay)
    ? requestedOverlay
    : null;

  const requestedFixture = query.get("fixture");

  const fixture =
    ["agent", "workspace", "shell", "computer", "composition", "atoms"].find(
      (kind) => kind === requestedFixture,
    ) ?? "foundation";

  const requestedState = query.get("state");

  const state = isVisualAgentState(requestedState) ? requestedState : "running";

  const workIndexState: VisualWorkIndexState = VISUAL_WORK_INDEX_STATES.includes(
    requestedState as VisualWorkIndexState,
  )
    ? (requestedState as VisualWorkIndexState)
    : "populated";

  const workspaceState: VisualWorkspaceState = isVisualWorkspaceState(requestedState)
    ? requestedState
    : "dock-review";
  return {
    fileListState,
    directoryState,
    sidebarOpen,
    settingsPane,
    shellOverlay,
    fixture,
    requestedState,
    state,
    workIndexState,
    workspaceState,
  };
}

function fixtureAppearance(query: URLSearchParams) {
  const requestedFontSize = query.get("font-size");
  const fontSize = requestedFontSize === null ? undefined : Number(requestedFontSize);
  const density = UI_DENSITY_MODES.find((mode) => mode === query.get("density"));
  const layout = APP_LAYOUTS.find((candidate) => candidate === query.get("layout"));
  const streamReveal = STREAM_REVEALS.find((mode) => mode === query.get("stream-reveal"));
  const uiFont = query.get("ui-font");
  const smoothing = query.get("smoothing");
  const requestedRadius = query.get("radius");
  const radiusScale = requestedRadius === null ? undefined : Number(requestedRadius);
  return {
    theme: fixtureTheme(query.get("theme")),
    motionScale: fixtureMotionScale(query.get("motion")),
    ...(fontSize !== undefined && Number.isFinite(fontSize) ? { fontSize } : {}),
    ...(density ? { density } : {}),
    ...(layout ? { layout } : {}),
    ...(streamReveal ? { streamReveal } : {}),
    colors: fixtureColors(query),
    ...(uiFont ? { uiFont } : {}),
    ...(radiusScale !== undefined && Number.isFinite(radiusScale) ? { radiusScale } : {}),
    ...(smoothing === null ? {} : { fontSmoothing: smoothing !== "off" }),
  };
}

function startFixture(messages: NotificationFeed, render: (node: ReactNode) => void): () => void {
  const VISUAL_CLOCK_STARTED_AT = performance.now();

  const restoreFixtureClock = installFixtureClock(
    () => VISUAL_NOW + Math.floor(performance.now() - VISUAL_CLOCK_STARTED_AT),
  );

  let currentRuntimeClient: FlameClient | undefined;
  const client = createVisualClient(() => {
    if (!currentRuntimeClient) throw new Error("Visual Runtime client is not configured");
    return currentRuntimeClient;
  }, messages);

  let retired = false;
  async function initialize() {
    const visualClient = client;
    const query = new URLSearchParams(window.location.search);
    const {
      fileListState,
      directoryState,
      sidebarOpen,
      settingsPane,
      shellOverlay,
      fixture,
      requestedState,
      state,
      workIndexState,
      workspaceState,
    } = fixtureSelection(query);
    const { colors, ...appearance } = fixtureAppearance(query);
    const { theme, motionScale } = appearance;

    const rootElement = document.documentElement;

    function extendRecordedSource(snapshot: RuntimeAgentSessionSnapshot) {
      if (!query.has("long-result")) return;
      const read = snapshot.items.find(
        (item) => item.body.type === "tool" && item.body.tool.name === "read",
      );
      if (!read || read.body.type !== "tool")
        throw new Error("The fixture needs a read call to show a long result");
      read.body.structured = {
        content: Array.from(
          { length: 82 },
          (_, index) =>
            `Recorded boundary observation ${String(index + 1).padStart(2, "0")} · 中文证据`,
        ).join("\n"),
        start_line: 1,
        end_line: 82,
        total_lines: 82,
      };
    }

    const requestedFullView = query.get("full-view") ?? undefined;

    const requestedReviewFiles = Number(query.get("review-files")) || undefined;

    const requestedLocale = query.get("locale") ?? FIXTURE_DEFAULT_LOCALE;

    rootElement.dataset.theme = theme;

    rootElement.style.setProperty("--motion-scale", String(motionScale));

    visualClient.theme.appearance.publishMotionScale(motionScale);

    if (motionScale === 0) rootElement.dataset.motion = "off";
    else delete rootElement.dataset.motion;

    if (appearance.fontSize !== undefined) {
      for (const [property, value] of Object.entries(
        uiTypeLadderCssVariables(appearance.fontSize),
      )) {
        rootElement.style.setProperty(property, value);
      }
    }

    rootElement.dataset.visualTheme = theme;

    const container = document.getElementById("root");

    if (!container) throw new Error("Visual fixture root element is missing");

    const requestedFileWatch = () => {
      const requested = query.get("file-watch");
      return isVisualFileWatchState(requested) ? requested : "watching";
    };

    const requestedUsageReports = () => {
      const requested = query.get("usage-reports");
      return isVisualArchiveState(requested) ? requested : undefined;
    };

    const requestedMemory = () => {
      const requested = query.get("memory");
      return {
        long: workspaceState === "dock-agent-memory-recorded",
        state: isVisualMemoryState(requested) ? requested : undefined,
      };
    };

    const requestedSkills = () => {
      const requested = query.get("skills");
      return {
        long: workspaceState === "dock-skills-catalog",
        state: isVisualSkillState(requested) ? requested : undefined,
      };
    };

    const requestedTools = () => {
      const requested = query.get("tools");
      return isVisualToolState(requested) ? requested : undefined;
    };

    const requestedMcp = () => {
      const requested = query.get("mcp");
      return isVisualMcpState(requested) ? requested : undefined;
    };

    const requestedHooks = () => {
      const requested = query.get("hooks");
      return isVisualHookState(requested) ? requested : undefined;
    };

    const requestedPlugins = () => {
      const requested = query.get("plugins");
      return { state: isVisualPluginState(requested) ? requested : undefined };
    };

    const requestedProviders = () => {
      const requested = query.get("providers");
      return isVisualProviderState(requested) ? requested : undefined;
    };

    const requestedScheduleCommand = () => {
      const requested = query.get("schedules");
      return isVisualScheduleCommand(requested) ? requested : undefined;
    };

    const requestedPullRequests = () => {
      const requested = query.get("reviews");
      return isVisualPullRequestState(requested) ? requested : undefined;
    };

    const requestedNativeSessions = () => {
      const requested = query.get("acp");
      return isVisualNativeSessionState(requested) ? requested : undefined;
    };

    const consoleUnavailable: Record<string, string> = {
      zh: "Lab 无法启动本机进程。",
      "zh-TW": "Lab 無法啟動本機程序。",
      ja: "Lab ではローカルプロセスを起動できません。",
      ko: "Lab에서는 로컬 프로세스를 시작할 수 없습니다.",
      es: "Lab no puede iniciar procesos locales.",
      fr: "Lab ne peut pas démarrer de processus locaux.",
      de: "Lab kann keine lokalen Prozesse starten.",
    };
    const documents = query.get("documents");
    const inbox = workspaceState === "dock-work-inbox";
    const inboxState = query.get("inbox");
    const emptyInbox = inbox && inboxState === "empty";

    const requestedResearch = () => {
      const requested = query.get("research");
      return isVisualResearchState(requested) ? requested : undefined;
    };

    const requestedBackground = () => {
      const requested = query.get("background");
      return isVisualBackgroundState(requested) ? requested : undefined;
    };
    const requestedWorktrees = () => {
      const requested = query.get("worktrees");
      return requested === "lost" ||
        requested === "changed" ||
        requested === "sessions" ||
        requested === "picker"
        ? requested
        : "ready";
    };

    async function installVisualRuntimeClient(
      snapshot: RuntimeAgentSessionSnapshot,
      capabilities: ServerCapabilities,
      readDiff: (signal?: AbortSignal) => Promise<Diff>,
      shell?: VisualShellSessions,
    ): Promise<FlameClient> {
      const transport = createVisualRuntimeTransport(snapshot, capabilities, readDiff, {
        feedback:
          fixture === "agent" && state === "feedback"
            ? (query.get("feedback") ?? "ready")
            : undefined,
        interruptTrajectory:
          workspaceState === "dock-trajectory" && query.get("trajectory") === "interrupted",
        failUsageRefresh:
          fixture === "workspace" &&
          workspaceState === "dock-usage" &&
          query.has("usage-refresh-error"),
        shell,
        consoleUnavailable: consoleUnavailable[requestedLocale],
        worktrees:
          shell || fixture === "agent"
            ? "ready"
            : workspaceState === "dock-worktrees"
              ? requestedWorktrees()
              : undefined,
        fork: shell || fixture === "agent" ? query.get("fork") : null,
        fileWatch: workspaceState === "dock-file-watch" ? requestedFileWatch() : undefined,
        usageReports: requestedUsageReports(),
        scheduleCommand: requestedScheduleCommand(),
        pullRequests: requestedPullRequests(),
        nativeSessions: requestedNativeSessions(),
        workInbox:
          inbox && !emptyInbox
            ? inboxState === "interrupted" || inboxState === "projects"
              ? inboxState
              : "ready"
            : undefined,
        documents: isVisualDocumentState(documents) ? documents : undefined,
        research: emptyInbox ? "empty" : requestedResearch(),
        background: requestedBackground(),
        modelFacts:
          workspaceState === "dock-schedules-models"
            ? SCROLLING_MODEL_FACTS
            : query.has("long-models")
              ? LONG_MODEL_FACTS
              : undefined,
        skills: requestedSkills(),
        memory: requestedMemory(),
        tools: requestedTools(),
        mcp: requestedMcp(),
        hooks: requestedHooks(),
        plugins: settingsPane === "plugins" ? requestedPlugins() : undefined,
        providers: requestedProviders(),
      });
      const client = createFlameClient(transport, { capabilities: () => capabilities });
      await loadPluginsForTest(
        definePlugin({
          name: "flame.visual.runtime-client",
          setup(ctx) {
            const notifyDirectoryChange = () => transport.notifyDirectoryChange();
            if (fixture === "workspace" && directoryState === "refresh-error")
              window.addEventListener(VISUAL_DIRECTORY_CHANGED_EVENT, notifyDirectoryChange);
            ctx.lifetime.defer(() => {
              window.removeEventListener(VISUAL_DIRECTORY_CHANGED_EVENT, notifyDirectoryChange);
              return client.close();
            });
          },
        }),
      );
      currentRuntimeClient = client;
      return client;
    }

    // Fixtures that render outside the workbench share the built-in themes.
    async function standaloneFixtureNode(): Promise<ReactNode> {
      const [
        { default: flameLight },
        { default: flameDark },
        { builtinVisualStyles },
        { defaultAccents },
      ] = await Promise.all([
        import("@/features/theme/themes/flame-light"),
        import("@/features/theme/themes/flame-dark"),
        import("@/features/theme/visualStyles/index"),
        import("@/features/theme/defaultAccents"),
      ]);
      for (const plugin of [
        flameLight(visualClient.theme.access.preference),
        flameDark(visualClient.theme.access.preference),
        defaultAccents,
        ...builtinVisualStyles,
      ]) {
        await loadPluginsForTest(plugin);
      }
      if (fixture === "composition") {
        const { createCompositionFixture } = await import("./compositionBaseline");
        const composition = await createCompositionFixture(requestedState ?? "one", (children) => (
          <FixturePresentation>{children}</FixturePresentation>
        ));
        currentRuntimeClient = composition.client;
        return composition.node;
      }
      if (fixture === "computer") {
        const { createComputerConsoleFixture } = await import("./computerConsoleFixture");
        const computer = await createComputerConsoleFixture(requestedState);
        currentRuntimeClient = computer.client;
        await loadPluginsForTest(
          definePlugin({
            name: "flame.visual.computer",
            setup(ctx) {
              ctx.lifetime.defer(computer.close);
            },
          }),
        );
        return computer.node;
      }
      if (fixture === "atoms") {
        const { VisualAtomsFixture } = await import("./VisualAtomsFixture");
        return <VisualAtomsFixture state={requestedState} />;
      }
      return <VisualFoundationFixture sidebarOpen={sidebarOpen} />;
    }

    async function fixtureNode(): Promise<ReactNode> {
      if (
        fixture === "foundation" ||
        fixture === "atoms" ||
        fixture === "computer" ||
        fixture === "composition"
      ) {
        return standaloneFixtureNode();
      }
      if (fixture === "workspace") {
        const [
          { VisualWorkspaceFixture },
          { installVisualWorkspaceFixture, visualWorkspaceRuntime },
        ] = await Promise.all([
          import("./VisualWorkspaceFixture"),
          import("./installVisualWorkspaceFixture"),
        ]);
        const agentState = query.get("agent-state") ?? (inbox && !emptyInbox ? "question" : null);
        const runtimeInput = visualWorkspaceRuntime(
          workspaceState,
          isVisualAgentState(agentState) ? agentState : undefined,
          requestedReviewFiles,
          query.get("review-path") ?? undefined,
        );
        extendRecordedSource(runtimeInput.snapshot);
        const runtimeClient = await installVisualRuntimeClient(
          runtimeInput.snapshot,
          runtimeInput.capabilities,
          runtimeInput.readDiff,
        );
        await installVisualWorkspaceFixture(
          visualClient,
          () => runtimeClient,
          workspaceState,
          theme,
          runtimeInput,
          {
            sidebarOpen,
            pane: settingsPane,
            fullViewId: requestedFullView,
            target:
              query.get("target") ??
              (workspaceState === "dock-documents" && documents === "linked"
                ? REPORT_TARGET
                : undefined),
            directoryState,
          },
        );
        return <VisualWorkspaceFixture state={workspaceState} directoryState={directoryState} />;
      }
      if (fixture === "shell") {
        const [{ VisualShellFixture }, { installVisualShellFixture, VisualShellSessions }] =
          await Promise.all([
            import("./VisualShellFixture"),
            import("./installVisualShellFixture"),
          ]);
        const finderTrouble = query.get("finder");
        const sessions = new VisualShellSessions(workIndexState, query.get("rename"));
        const runtimeClient = await installVisualRuntimeClient(
          structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS.idle),
          VISUAL_CAPABILITIES,
          async () => {
            throw new Error("The shell fixture has no workspace diff read");
          },
          sessions,
        );
        await installVisualShellFixture(
          visualClient,
          () => runtimeClient,
          sessions,
          theme,
          sidebarOpen,
          shellOverlay,
          query.has("long-session-action"),
          isVisualFinderTrouble(finderTrouble) ? finderTrouble : null,
        );
        return <VisualShellFixture state={workIndexState} />;
      }
      const [{ VisualAgentStateFixture }, { installVisualAgentFixture }, { VisualShellSessions }] =
        await Promise.all([
          import("./VisualAgentStateFixture"),
          import("./installVisualAgentFixture"),
          import("./installVisualShellFixture"),
        ]);
      const output = query.has("long-output")
        ? Array.from({ length: 50_000 }, (_, index) =>
            index === 31_415
              ? "build output li\u001b[31mne 31415\u001b[0m"
              : `build output line ${index}`,
          ).join("\n")
        : undefined;
      if (query.has("resume-ready") && state !== "delegated")
        throw new Error("Only the delegated fixture has a parked approval tree");
      const questionArrival = query.has("question-arrival");
      if (questionArrival && state !== "question")
        throw new Error("Question arrival requires the two-question fixture");
      const approvalArrival = query.has("approval-arrival");
      if (approvalArrival && state !== "waiting")
        throw new Error("Approval arrival requires the waiting fixture");
      const snapshot = query.has("resume-ready")
        ? delegatedApprovalSnapshot()
        : approvalArrival
          ? arrivingApprovalSnapshot()
          : structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS[state]);
      const evidenceArrival = query.get("evidence-arrival");
      if (
        evidenceArrival !== null &&
        (state !== "answer-opening" ||
          (evidenceArrival !== "reply" && evidenceArrival !== "search"))
      )
        throw new Error(
          "Evidence arrival requires the answer-opening fixture and a reply or search",
        );
      const streamArrival = query.has("stream-arrival");
      if (
        streamArrival &&
        state !== "long-content" &&
        state !== "long-conversation" &&
        state !== "table-reading" &&
        state !== "numeric-tables" &&
        state !== "delegated" &&
        state !== "genui-report"
      )
        throw new Error(
          "Stream arrival requires the long-content, long-conversation, table-reading, numeric-tables, delegated or genui-report fixture",
        );
      const withoutPlugins = new Set(query.get("without")?.split(",") ?? []);
      for (const plugin of withoutPlugins)
        if (!["coding-prompts", "goals", "genui", "selection-quote"].includes(plugin))
          throw new Error(`The Agent fixture cannot withdraw "${plugin}"`);
      extendRecordedSource(snapshot);
      const sessions = new VisualShellSessions("empty", null);
      const runtimeClient = await installVisualRuntimeClient(
        snapshot,
        VISUAL_CAPABILITIES,
        async () => {
          throw new Error("The Agent fixture has no workspace diff read");
        },
        sessions,
      );
      const { view, delivery } = await installVisualAgentFixture(
        visualClient,
        () => runtimeClient,
        state,
        output,
        snapshot,
        VISUAL_CAPABILITIES,
        fileListState,
        questionArrival || approvalArrival
          ? "request"
          : streamArrival
            ? "stream"
            : (evidenceArrival ?? undefined),
        withoutPlugins,
        sessions,
      );
      visualClient.workspace.layout.setState({
        sidebarCollapsed: !sidebarOpen,
        sidebarLayout: null,
      });
      return <VisualAgentStateFixture state={state} view={view} delivery={delivery} />;
    }

    const { i18nPlugin } = await import("@/features/i18n/index");
    const { visualLocalePackages } = await import("./localePackages");

    await loadPluginsForTest(i18nPlugin, visualLocalePackages);

    const locale = lookupExtensionByKey(LOCALE, requestedLocale);

    if (!locale) throw new Error(`Visual locale is not registered: ${requestedLocale}`);

    await selectLocale(locale);

    const node = await fixtureNode();

    visualClient.theme.store.setState({ ...appearance, ...colors });

    visualClient.theme.start();

    function FixturePresentation({ children }: { children: ReactNode }) {
      return (
        <visualClient.Wrapper>
          <ApplicationSurface>{children}</ApplicationSurface>
        </visualClient.Wrapper>
      );
    }

    if (retired) return;
    render(<FixturePresentation>{node}</FixturePresentation>);

    const FIXTURE_FACES = ['1rem "JetBrains Mono"'];

    function shellArrived(deadlineMs: number): Promise<void> {
      return new Promise((resolve, reject) => {
        const expiry = performance.now() + deadlineMs;
        const check = () => {
          if (retired) {
            resolve();
            return;
          }
          const pending = rootElement.querySelector("[data-surface-pending]");
          if (container!.firstElementChild && !pending) resolve();
          else if (performance.now() > expiry)
            reject(new Error("fixture surfaces did not settle before the readiness deadline"));
          else requestAnimationFrame(check);
        };
        check();
      });
    }

    const ARRIVAL_DEADLINE_MS = 8000;

    function renderedFrame(): Promise<void> {
      return new Promise((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      );
    }

    // Arrived surfaces request their own faces, such as KaTeX's, only once laid out.
    await Promise.all(FIXTURE_FACES.map((face) => document.fonts.load(face)))
      .then(() => shellArrived(ARRIVAL_DEADLINE_MS))
      .then(renderedFrame)
      .then(() => document.fonts.ready)
      .then(renderedFrame)
      .then(async () => {
        if (retired) return;
        if (fixture === "agent" && fileListState !== undefined) {
          const input = container.querySelector("textarea");
          if (!input) throw new Error("file suggestions require the mounted Composer");
          input.setSelectionRange(
            VISUAL_FILE_MENTION_DRAFT.length,
            VISUAL_FILE_MENTION_DRAFT.length,
          );
          await renderedFrame();
          visualClient.composer.access.focus();
        }
        rootElement.dataset.visualReady = "";
      });
  }
  const ready = initialize().catch((error: unknown) => {
    if (!retired)
      render(<pre role="alert">{error instanceof Error ? error.message : String(error)}</pre>);
  });
  return () => {
    retired = true;
    restoreFixtureClock();
    void ready
      .then(() => client.dispose())
      .catch((error: unknown) => console.error("fixture disposal failed", error));
  };
}

root.render(<WindowNotifications start={startFixture} />);
const disposeMarkdownCopy = installMarkdownCopy(document);
const unmount = () => {
  disposeMarkdownCopy();
  root.unmount();
};
const unbindPage = bindClientPageLifecycle(window, unmount);
disposeOnHmr(() => {
  unbindPage();
  unmount();
});
