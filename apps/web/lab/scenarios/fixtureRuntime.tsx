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
import { type ServerCapabilities, type Diff, type Session } from "@flame/runtime-client/wire";
import {
  VISUAL_REMOVE_SCHEDULE_EVENT,
  createVisualRuntimeTransport,
} from "./createVisualRuntimeTransport";
import { LONG_MODEL_FACTS, SCROLLING_MODEL_FACTS } from "./runtimeSnapshots";
import { VISUAL_LONG_SKILL_DOCUMENTS } from "./skillSnapshots";
import { VISUAL_LONG_MEMORY_PAGE, VISUAL_LONG_USER_MEMORY_PAGE } from "./componentSnapshots";
import { definePlugin } from "@/extensions/definePlugin";
import { createRoot } from "react-dom/client";
import { type ReactNode } from "react";
import { FIXTURE_DEFAULT_LOCALE, fixtureColors, fixtureTheme } from "../selection";
import { QueryClientProvider } from "@tanstack/react-query";
import { MotionConfig } from "motion/react";
import "@flame/ui/styles.css";
import { TooltipProvider, FontScaleProvider } from "@flame/ui";
import { CodeHighlighting } from "@/lib/highlight/CodeHighlighting";
import { queryClient } from "@/lib/queryClient";
import { LOCALE } from "@/features/i18n/public/extensionPoints";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { selectLocale } from "@/features/i18n/application/localeSelection";
import { uiTypeLadderCssVariables } from "@/features/theme/kit/typeLadder";
import { APP_LAYOUTS, UI_DENSITY_MODES } from "@/features/theme/kit/appearance";
import { VisualFoundationFixture } from "./VisualFoundationFixture";
import {
  VISUAL_AGENT_STATES,
  RUNTIME_AGENT_SESSION_SNAPSHOTS,
  type RuntimeAgentSessionSnapshot,
  type VisualAgentState,
  delegatedApprovalSnapshot,
} from "./agentSessionSnapshots";
import {
  VISUAL_WORK_INDEX_STATES,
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

  const state: VisualAgentState = VISUAL_AGENT_STATES.includes(requestedState as VisualAgentState)
    ? (requestedState as VisualAgentState)
    : "running";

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
        (item) => item.type === "toolCall" && item.tool.name === "read",
      );
      if (!read || read.type !== "toolCall")
        throw new Error("The fixture needs a read call to show a long result");
      read.tool.result = {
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

    rootElement.classList.remove("theme-light", "theme-dark");

    rootElement.classList.add(`theme-${theme}`);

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

    async function installVisualRuntimeClient(
      snapshot: RuntimeAgentSessionSnapshot,
      capabilities: ServerCapabilities,
      readDiff: (signal?: AbortSignal) => Promise<Diff>,
      acceptSkillProposals = false,
      sessionCatalog?: readonly Session[],
    ): Promise<FlameClient> {
      const transport = createVisualRuntimeTransport(snapshot, capabilities, readDiff, {
        acceptSkillProposals,
        failUsageRefresh:
          fixture === "workspace" &&
          workspaceState === "dock-usage" &&
          query.has("usage-refresh-error"),
        sessionCatalog,
        modelFacts:
          workspaceState === "dock-schedules-models"
            ? SCROLLING_MODEL_FACTS
            : query.has("long-models")
              ? LONG_MODEL_FACTS
              : undefined,
        skillDocuments:
          workspaceState === "dock-skills-catalog" ? VISUAL_LONG_SKILL_DOCUMENTS : undefined,
        memoryPages:
          workspaceState === "dock-agent-memory-recorded"
            ? { project: VISUAL_LONG_MEMORY_PAGE, user: VISUAL_LONG_USER_MEMORY_PAGE }
            : undefined,
        mcpServers: query.has("mcp-transport")
          ? [
              {
                id: {
                  origin: { type: "user" },
                  name: query.has("long-mcp")
                    ? "workspace-permissions-toolserver"
                    : "workspace-tools",
                },
                revision: "visual-mcp-revision",
                connection:
                  query.get("mcp-transport") === "streamableHttp"
                    ? {
                        type: "streamableHttp",
                        url: "https://example.invalid/mcp",
                        authorizationMasked: "synthetic-mask",
                      }
                    : { type: "stdio", command: "npx", args: [] },
                handshakeTimeout: { type: "bounded", seconds: 30 },
                status: query.has("long-mcp")
                  ? { type: "failed", error: { type: "mcp_configuration_failed" } }
                  : { type: "connected", toolCount: 1 },
              },
            ]
          : undefined,
      });
      const client = createFlameClient(transport, { capabilities: () => capabilities });
      await loadPluginsForTest(
        definePlugin({
          name: "flame.visual.runtime-client",
          setup(ctx) {
            const removeSchedule = (event: Event) => {
              if (!(event instanceof CustomEvent) || typeof event.detail !== "string")
                throw new Error("visual schedule removal requires a record identity");
              transport.removeSchedule(event.detail);
            };
            window.addEventListener(VISUAL_REMOVE_SCHEDULE_EVENT, removeSchedule);
            const notifyDirectoryChange = () => transport.notifyDirectoryChange();
            if (fixture === "workspace" && directoryState === "refresh-error")
              window.addEventListener(VISUAL_DIRECTORY_CHANGED_EVENT, notifyDirectoryChange);
            ctx.lifetime.defer(() => {
              window.removeEventListener(VISUAL_REMOVE_SCHEDULE_EVENT, removeSchedule);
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
        const runtimeInput = visualWorkspaceRuntime(
          workspaceState,
          VISUAL_AGENT_STATES.includes(query.get("agent-state") as VisualAgentState)
            ? (query.get("agent-state") as VisualAgentState)
            : undefined,
          requestedReviewFiles,
          query.get("review-path") ?? undefined,
        );
        extendRecordedSource(runtimeInput.snapshot);
        const runtimeClient = await installVisualRuntimeClient(
          runtimeInput.snapshot,
          runtimeInput.capabilities,
          runtimeInput.readDiff,
          query.get("skills-commands") === "accept",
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
            directoryState,
          },
        );
        return <VisualWorkspaceFixture state={workspaceState} directoryState={directoryState} />;
      }
      if (fixture === "shell") {
        const [{ VisualShellFixture }, { installVisualShellFixture, visualShellSessionCatalog }] =
          await Promise.all([
            import("./VisualShellFixture"),
            import("./installVisualShellFixture"),
          ]);
        const runtimeClient = await installVisualRuntimeClient(
          structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS.idle),
          VISUAL_CAPABILITIES,
          async () => {
            throw new Error("The shell fixture has no workspace diff read");
          },
          false,
          visualShellSessionCatalog(workIndexState),
        );
        await installVisualShellFixture(
          visualClient,
          () => runtimeClient,
          workIndexState,
          theme,
          sidebarOpen,
          shellOverlay,
          query.has("long-session-action"),
        );
        return <VisualShellFixture state={workIndexState} />;
      }
      const [{ VisualAgentStateFixture }, { installVisualAgentFixture }] = await Promise.all([
        import("./VisualAgentStateFixture"),
        import("./installVisualAgentFixture"),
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
      const snapshot = query.has("resume-ready")
        ? delegatedApprovalSnapshot()
        : structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS[state]);
      const questionArrival = query.has("question-arrival");
      if (questionArrival && state !== "question")
        throw new Error("Question arrival requires the two-question fixture");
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
      if (streamArrival && state !== "long-content" && state !== "delegated")
        throw new Error("Stream arrival requires the long-content or delegated fixture");
      const withoutPlugins = new Set(query.get("without")?.split(",") ?? []);
      for (const plugin of withoutPlugins)
        if (plugin !== "coding-prompts" && plugin !== "goals")
          throw new Error(`The Agent fixture cannot withdraw "${plugin}"`);
      extendRecordedSource(snapshot);
      const runtimeClient = await installVisualRuntimeClient(
        snapshot,
        VISUAL_CAPABILITIES,
        async () => {
          throw new Error("The Agent fixture has no workspace diff read");
        },
      );
      const { view, delivery } = await installVisualAgentFixture(
        visualClient,
        () => runtimeClient,
        state,
        output,
        snapshot,
        VISUAL_CAPABILITIES,
        fileListState,
        questionArrival ? "question" : streamArrival ? "stream" : (evidenceArrival ?? undefined),
        withoutPlugins,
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
          <QueryClientProvider client={queryClient}>
            <MotionConfig reducedMotion="user">
              <FontScaleProvider fontSize={visualClient.theme.store.getState().fontSize ?? 14}>
                <CodeHighlighting>
                  <TooltipProvider>{children}</TooltipProvider>
                </CodeHighlighting>
              </FontScaleProvider>
            </MotionConfig>
          </QueryClientProvider>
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
          const restoringDrafts =
            visualClient.composer.store.getState().persistenceState.status === "loading";
          if (container!.firstElementChild && !pending && !restoringDrafts) resolve();
          else if (performance.now() > expiry)
            reject(
              new Error(
                "fixture surfaces or draft storage did not settle before the readiness deadline",
              ),
            );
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
