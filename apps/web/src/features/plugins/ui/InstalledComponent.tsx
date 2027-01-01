import type { HostContext, HostComponent } from "@/features/plugins/adapters/componentContext";
import type { AssistantBlockProps } from "@/features/chat/public/assistantBlocks";
import type { Source, ComponentScope, PluginClientComponent } from "@flame/runtime-client/wire";

import { captureClientTelemetry } from "@/lib/observability/clientTelemetry";
import { reportPluginError } from "@/extensions/errors";
import {
  Component,
  use,
  useMemo,
  useState,
  useSyncExternalStore,
  type ErrorInfo,
  type ReactNode,
} from "react";
import { useLocale, useT } from "@/lib/i18n/index";
import {
  EmptyState,
  Button,
  NoticeTray,
  PanelStandIn,
  SkeletonText,
  usePlacement,
} from "@flame/ui";
import { RealmError } from "@frame/runtime/browser";
import { iconGlyph } from "@/ui/icons/index";
import { FailureDetails } from "@/ui/index";
import { Waiting } from "@/ui/deferred";
import { failureDiagnostics } from "@/lib/diagnostics";
import type {
  CapturedFile,
  CapturedComposer,
  ComposerReference,
  CapturedProject,
  CapturedSession,
  CapturedToolResult,
  CapturedMessage,
  WorkspaceContext,
  ComponentComposition,
  ComponentReference,
  ComponentViews,
  ComposerStatusInput,
  SaveFileRequest,
} from "@flame/component-sdk";
import { useOptionalWorkspace, type WorkspaceAccess } from "@/features/workspace/public/workspace";
import { WorkspaceFolderContext } from "@/features/workspace/public/fileBrowser";
import { rememberWorkspaceViewReload } from "@/features/workspace/public/viewReloadFocus";
import { captureWorkspaceFiles } from "@/features/plugins/adapters/componentWorkspace";
import { configurationId, packageId, packageScopedId } from "@/features/plugins/adapters/packages";
import { settingsPaneForIntent } from "@/features/settings/public/intent";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import {
  isWorkspaceResolving,
  resolvedWorkspaceCwd,
  resolvedWorkspaceId,
  useActiveSessionId,
  useActiveSessionWorkspace,
  useConversationKey,
} from "@/features/agent/public/session";
import { useSessionApprovalMode } from "@/features/agent/public/approvalPolicy";
import { useActiveHistoryId, useActiveSessionPlan } from "@/features/agent/public/sessionMaterial";
import { tupleKey } from "@/lib/tupleKey";
import { useWorkspaceFileFocus } from "@/features/workspace/public/navigation";
import { useOpenRequest } from "@/features/workspace/public/useOpenRequest";
import { useAgent, type AgentAccess } from "@/features/agent/public/agent";
import { registerSessionReviews } from "@/features/navigation/public/sessionReviews";
import { useActiveSessionProject } from "@/features/projects/public/projects";
import {
  useNotifications,
  type NotificationAccess,
} from "@/features/notifications/public/notifier";
import type { FlameClient } from "@flame/runtime-client";
import type { ContributionScope } from "@/extensions/definePlugin";
import { lookupExtensionPoint } from "@/extensions/selectors/extensions";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
import type { RuntimeProcess } from "@/features/connection/public/services";
import {
  useRuntimeCatalogGeneration,
  useRuntimeProcess,
} from "@/features/connection/public/runtime";
import { useRuntimeLocationLabel } from "@/features/connection/public/runtimeLocation";
import { useSubmitCapturedAgentInput } from "@/features/agent/public/input";
import {
  type ComposerAccess,
  useComposer,
  useOptionalComposer,
} from "@/features/composer/public/composer";
import {
  captureInteraction,
  type SubmitCapturedAgentInput,
} from "@/features/plugins/adapters/interaction";
import {
  createClientCommandRegistration,
  createComposerSlashCommandRegistration,
  createMessageSearchRegistration,
  createTextSelectionActionRegistration,
} from "@/features/plugins/adapters/clientCommands";
import { useSayReload } from "@/features/plugins/public/reloadMessage";
import {
  createComponentNotifications,
  createComponentSettlementSubscription,
} from "@/features/plugins/adapters/clientNotifications";
export function componentFailureScope(
  component: ComponentReference,
  process: RuntimeProcess,
): string {
  return `installed component\ninstallation: ${component.installationId}\nrelease: ${component.release}\ncomponent: ${component.componentId}\nruntime: ${process.id}`;
}

type ComponentFailure = { kind: "render"; diagnostics?: string } | { kind: "reload_required" };

export class ComponentBoundary extends Component<
  {
    children: ReactNode;
    scope: string;
    fallback?: ReactNode;
    resetKey?: unknown;
    onFailure?: () => void;
    reload?: () => Promise<void>;
    // Effects and toolbar actions have no surface to recover in, so their
    // failure goes to plugin diagnostics instead of displacing the host layout.
    report?: (error: unknown, diagnostics: string) => void;
  },
  { failure: ComponentFailure | null; resetKey: unknown }
> {
  override state: { failure: ComponentFailure | null; resetKey: unknown } = {
    failure: null,
    resetKey: this.props.resetKey,
  };
  static getDerivedStateFromProps(props: { resetKey?: unknown }, state: { resetKey: unknown }) {
    return props.resetKey !== state.resetKey ? { failure: null, resetKey: props.resetKey } : null;
  }
  static getDerivedStateFromError(error: unknown) {
    const failure: ComponentFailure =
      error instanceof RealmError && error.code === "reload_required"
        ? { kind: "reload_required" }
        : { kind: "render" };
    return { failure };
  }
  override componentDidCatch(error: unknown, info: ErrorInfo) {
    if (this.state.failure?.kind === "render") {
      const diagnostics = [
        failureDiagnostics(this.props.scope, error),
        `react component stack: ${info.componentStack ?? "unavailable"}`,
      ].join("\n");
      this.setState({ failure: { kind: "render", diagnostics } });
      this.props.report?.(error, diagnostics);
    }
    this.props.onFailure?.();
  }
  override render() {
    const { failure } = this.state;
    if (!failure) return this.props.children;
    if (this.props.report) return null;
    // The window says once what a reload is for. Content the host can show itself stays.
    if (failure.kind === "reload_required" && this.props.fallback) return this.props.fallback;
    return (
      <>
        {this.props.fallback}
        <ComponentRecovery failure={failure} reload={this.props.reload} />
      </>
    );
  }
}

export function ComponentLoading() {
  const t = useT();
  return (
    use(Waiting) ?? (
      <PanelStandIn>
        <SkeletonText label={t("common.loading")} />
      </PanelStandIn>
    )
  );
}

function ComponentRecovery({
  failure,
  reload,
}: {
  failure: ComponentFailure;
  reload?: () => Promise<void>;
}) {
  const t = useT();
  const { density, visible } = usePlacement();
  const runtimeStore = useRuntimeProcess()?.storeNamespace;
  const [pending, setPending] = useState(false);
  const [reloadError, setReloadError] = useState<string>();
  const retry = (origin: HTMLElement) => {
    if (!reload || pending) return;
    const cancelFocusReturn = rememberWorkspaceViewReload(origin, runtimeStore);
    setPending(true);
    void reload()
      .catch((error: unknown) => {
        cancelFocusReturn?.();
        setReloadError(failureDiagnostics("installed component reload", error));
      })
      .finally(() => setPending(false));
  };
  const reloadRequired = failure.kind === "reload_required";
  const isView = density !== null;
  useSayReload(reloadRequired && reload !== undefined && isView && visible);
  const diagnostics = [failure.kind === "render" ? failure.diagnostics : undefined, reloadError]
    .filter(Boolean)
    .join("\n\n");
  return (
    <PanelStandIn role={reloadRequired && !reloadError ? "status" : "alert"}>
      <EmptyState
        align="start"
        title={t(reloadRequired ? "window.reload.panels" : "plugins.view.failed")}
        sub={diagnostics && <FailureDetails diagnostics={diagnostics} />}
        action={
          reload && (
            <Button
              size="sm"
              variant="tertiary"
              isPending={pending}
              onClick={(event) => retry(event.currentTarget)}
            >
              {t("window.reload")}
            </Button>
          )
        }
      />
    </PanelStandIn>
  );
}

// The draft is captured with the context, so a later Session switch cannot
// redirect a component's text into another conversation.
function captureComposer(
  composer: ComposerAccess,
  component: ComponentReference,
  signal: AbortSignal,
): CapturedComposer {
  const add = composer.captureAddReference();
  const held = composer.captureHeldReferences();
  const addImage = composer.captureAddImage();
  const heldId = (id: string) => packageScopedId(component.installationId, id);
  const checked = ({ label, text }: ComposerReference) => {
    if (!label.trim() || /[\r\n]/.test(label)) throw new Error("Reference label must be one line.");
    if (!text.trim()) throw new Error("Reference text is empty.");
    return { label, text };
  };
  return Object.freeze({
    addImage(file: File) {
      signal.throwIfAborted();
      return addImage(file);
    },
    addReference(reference: ComposerReference) {
      signal.throwIfAborted();
      return add(checked(reference));
    },
    references: Object.freeze({
      put(id: string, reference: ComposerReference) {
        signal.throwIfAborted();
        return held.put({ ...checked(reference), id: heldId(id) });
      },
      remove(id: string) {
        signal.throwIfAborted();
        held.remove(heldId(id));
      },
      has: (id: string) => held.has(heldId(id)),
      subscribe: held.subscribe,
    }),
  });
}

function capturedFile(file: CapturedFile): CapturedFile {
  return Object.freeze({
    ...file,
    source: Object.freeze({ ...file.source }),
  });
}

function capturedWorkspace(workspace: WorkspaceContext): WorkspaceContext {
  return Object.freeze({
    ...workspace,
    focus: workspace.focus ? Object.freeze({ ...workspace.focus }) : undefined,
  });
}

type ViewNavigation = Pick<
  WorkspaceAccess["navigation"],
  | "openView"
  | "openSettings"
  | "replaceViewTarget"
  | "focusWhenOpened"
  | "viewHref"
  | "viewReference"
  | "taskViewReference"
  | "subscribeViewTarget"
>;

// Related views require a currently admitted dependency of the calling component.
function captureViews(
  navigation: ViewNavigation,
  component: ComponentReference,
  signal: AbortSignal,
  owner?: { runtime: FlameClient; binding: Source },
): ComponentViews {
  const view = (componentId: string) => packageScopedId(component.installationId, componentId);
  return Object.freeze({
    open(componentId: string, target?: string, origin?: HTMLElement) {
      signal.throwIfAborted();
      navigation.openView(view(componentId), { origin, target });
    },
    replaceTarget(target: string | null) {
      signal.throwIfAborted();
      navigation.replaceViewTarget(view(component.componentId), target);
    },
    focusWhenOpened(field: HTMLElement) {
      if (signal.aborted) return () => {};
      return navigation.focusWhenOpened(view(component.componentId), field);
    },
    href: (componentId: string, target?: string) => navigation.viewHref(view(componentId), target),
    reference: (componentId: string, target: string) =>
      navigation.viewReference(view(componentId), target),
    taskReference: (componentId: string, target: string, openedTarget: string) =>
      signal.aborted
        ? undefined
        : navigation.taskViewReference(view(componentId), target, openedTarget),
    openRelatedMaterial:
      owner &&
      (async (
        dependency: string,
        installationId: string,
        material: string,
        target?: string,
        origin?: HTMLElement,
      ) => {
        signal.throwIfAborted();
        if (!material) throw new Error("A related view requires a workspace material.");
        const requirements = await owner.runtime.bindings.resolve(
          { kind: "requirements", owner: owner.binding },
          signal,
        );
        signal.throwIfAborted();
        const provider = requirements.requirements
          .find((entry) => entry.id === dependency)
          ?.bindings.find((binding) => binding.installationId === installationId);
        if (!requirements.ready || !provider) {
          throw new Error("A related view requires a currently admitted plugin dependency.");
        }
        const matches = lookupExtensionPoint(WORKSPACE_VIEW).filter(
          (entry) =>
            entry.material === material &&
            entry.release?.installationId === installationId &&
            entry.release.release === provider.release,
        );
        if (matches.length !== 1) {
          throw new Error("The selected provider must offer exactly one matching workspace view.");
        }
        navigation.openView(matches[0]!.id, { origin, target });
      }),
    openSettings(page: string, origin?: HTMLElement) {
      signal.throwIfAborted();
      const own = (target: string) => navigation.openSettings(PLUGINS_PANE, { origin, target });
      if (page === "plugin") {
        own(packageId(component.installationId));
      } else if (page === "configuration") {
        own(configurationId(component.installationId));
      } else {
        navigation.openSettings(settingsPaneForIntent(page), { origin });
      }
    },
    subscribeTarget(listener: (target: string) => void) {
      signal.throwIfAborted();
      const stop = navigation.subscribeViewTarget(view(component.componentId), (target) => {
        if (!signal.aborted) listener(target);
      });
      signal.addEventListener("abort", stop, { once: true });
      return () => {
        signal.removeEventListener("abort", stop);
        stop();
      };
    },
  });
}

class ComponentInstance {
  private controller = new AbortController();
  private listeners = new Set<() => void>();
  private context: HostContext;
  constructor(private readonly sources: ComponentSources) {
    this.context = this.capture();
  }
  private capture(): HostContext {
    const signal = AbortSignal.any([
      this.controller.signal,
      this.sources.lifetime.lifetime.signal,
      this.sources.resources,
    ]);
    const track: HostContext["track"] = (operation) =>
      this.sources.lifetime.track(() => operation(signal));
    const { agent, captureFocusReturn, openRequest } = this.sources;
    const component = Object.freeze({ ...this.sources.component });
    const runtime = this.sources.runtime;
    const workspace = this.sources.workspace && capturedWorkspace(this.sources.workspace);
    const { toolResult, message, block } = this.sources;
    const origin = toolResult
      ? {
          sessionId: toolResult.sessionId,
          historyId: toolResult.historyId,
          runId: toolResult.runId,
          itemId: toolResult.id,
        }
      : block && message?.runId
        ? {
            sessionId: message.sessionId,
            historyId: message.historyId,
            runId: message.runId,
            itemId: message.itemId,
            block,
          }
        : undefined;
    const context: HostContext = Object.freeze({
      runtime,
      runtimeIdentity: this.sources.process,
      historyId: this.sources.historyId,

      component,
      sessionId: this.sources.sessionTarget?.id ?? this.sources.sessionId,
      sessionTarget: this.sources.sessionTarget
        ? Object.freeze({ ...this.sources.sessionTarget })
        : undefined,
      message: this.sources.message,
      toolResult: this.sources.toolResult,
      composer: this.sources.composer
        ? captureComposer(this.sources.composer, component, signal)
        : undefined,
      interaction:
        origin && this.sources.submitInput
          ? captureInteraction(runtime, this.sources.submitInput, origin, signal, track)
          : undefined,
      file: this.sources.file && capturedFile(this.sources.file),
      workspace,
      workspaceFiles:
        workspace && this.sources.workspaceAccess && this.sources.placement === "workspaceView"
          ? captureWorkspaceFiles(
              this.sources.workspaceAccess,
              this.sources.notificationAccess.messages,
              workspace.hostPath,
              workspace.workspaceId,
              signal,
              track,
              this.sources.folderVisitId,
            )
          : undefined,
      project: this.sources.project ? Object.freeze({ ...this.sources.project }) : undefined,
      binding: this.sources.binding ? structuredClone(this.sources.binding) : undefined,
      captureFocusReturn:
        captureFocusReturn &&
        ((origin) => {
          signal.throwIfAborted();
          const restore = captureFocusReturn(origin);
          return restore
            ? () => {
                if (!signal.aborted) restore();
              }
            : null;
        }),
      openSession: (sessionId, options) => {
        signal.throwIfAborted();
        const request = options?.request && { ...options.request, sessionId };
        if (request && !openRequest) return Promise.resolve("superseded");
        return track(async (reading) => {
          const outcome = await agent.openExistingAgentSession(sessionId, reading, options);
          if (outcome !== "opened" || !request) return outcome;
          if (agent.getActiveSessionId() !== sessionId) return "superseded";
          openRequest?.(request);
          return outcome;
        });
      },
      views:
        this.sources.views &&
        captureViews(
          this.sources.views,
          component,
          signal,
          this.sources.binding && { runtime, binding: this.sources.binding },
        ),
      registerSessionReviews:
        this.sources.placement === "clientEffect" && this.sources.views
          ? (reviews) =>
              registerSessionReviews(
                component.installationId,
                signal,
                reviews,
                (review, origin) => {
                  void context
                    .openSession?.(review.sessionId)
                    .then((outcome) => {
                      if (!signal.aborted && outcome === "opened") {
                        context.views?.open(review.componentId, review.target, origin);
                      }
                    })
                    .catch((error: unknown) => {
                      if (!signal.aborted) {
                        reportPluginError(packageId(component.installationId), "events", error);
                      }
                    });
                },
              )
          : undefined,
      ...this.effectCapabilities(signal, component),
      notifications: createComponentNotifications(
        this.sources.lifetime,
        signal,
        component,
        this.sources.notificationAccess,
      ),
      saveFile: (request: SaveFileRequest) => {
        signal.throwIfAborted();
        return track(() => this.sources.saveFile(request));
      },
      signal,
      telemetry: captureClientTelemetry(signal),
      track,
      compose: (composition: ComponentComposition) => {
        signal.throwIfAborted();
        return this.sources.compose(context, composition);
      },
    } satisfies HostContext);
    return context;
  }
  // Only client effects observe root Run settlements. Commands come from them and
  // from the placements that act on the Session in view.
  private effectCapabilities(
    signal: AbortSignal,
    component: HostContext["component"],
  ): Pick<
    HostContext,
    | "registerCommand"
    | "registerComposerSlashCommand"
    | "registerMessageSearch"
    | "registerTextSelectionAction"
    | "subscribeRootRunSettlements"
  > {
    const placement = this.sources.placement;
    const commandRegistration = () =>
      createClientCommandRegistration(
        this.sources.lifetime,
        signal,
        component,
        this.sources.agent,
        this.sources.notificationAccess.messages,
      );
    const slashCommandRegistration = () =>
      createComposerSlashCommandRegistration(
        this.sources.lifetime,
        signal,
        component,
        this.sources.notificationAccess.messages,
      );
    if (placement !== "clientEffect" && placement !== "sharedClientEffect") {
      return {
        registerCommand:
          placement === "transcriptSearch"
            ? commandRegistration()
            : () => {
                throw new Error(
                  "Client command registration requires an effect or transcript search.",
                );
              },
        registerComposerSlashCommand:
          placement === "composerToolbar"
            ? slashCommandRegistration()
            : () => {
                throw new Error(
                  "Slash command registration requires an effect or composer toolbar.",
                );
              },
        registerMessageSearch: () => {
          throw new Error("Message search registration requires clientEffect placement.");
        },
        registerTextSelectionAction: () => {
          throw new Error("Text selection action registration requires clientEffect placement.");
        },
        subscribeRootRunSettlements: () => {
          throw new Error("Root run observation requires clientEffect placement.");
        },
      };
    }
    const captureAddReference = this.sources.captureAddReference;
    return {
      registerCommand: commandRegistration(),
      registerComposerSlashCommand: slashCommandRegistration(),
      registerMessageSearch: createMessageSearchRegistration(this.sources.lifetime, signal),
      registerTextSelectionAction: captureAddReference
        ? createTextSelectionActionRegistration(
            this.sources.lifetime,
            signal,
            component,
            captureAddReference,
            this.sources.notificationAccess.messages,
          )
        : () => {
            throw new Error("Text selection actions require the Composer.");
          },
      subscribeRootRunSettlements: createComponentSettlementSubscription(
        this.sources.lifetime,
        signal,
        component,
        this.sources.agent.subscribeRootRunSettlements,
      ),
    };
  }
  retire = () => this.controller.abort();
  getSnapshot = () => (this.context.signal.aborted ? null : this.context);
  subscribe = (listener: () => void) => {
    if (this.controller.signal.aborted) {
      this.controller = new AbortController();
      this.context = this.capture();
    }
    this.listeners.add(listener);
    this.context.signal.addEventListener("abort", listener, { once: true });
    listener();
    return () => {
      this.context.signal.removeEventListener("abort", listener);
      this.listeners.delete(listener);
      if (!this.listeners.size) this.controller.abort();
    };
  };
}

function RenderingInstance({
  entry: Entry,
  instance,
  input,
  contribution,
  children,
  fallback,
  report,
  locale,
  runtimeLabel,
}: InstalledComponentProps & {
  instance: ComponentInstance;
  locale: string;
  runtimeLabel: string | undefined;
}) {
  const captured = useSyncExternalStore(instance.subscribe, instance.getSnapshot);
  // A translated label shares the captured operations and their cancellation signal.
  const context = useMemo(
    () =>
      captured && runtimeLabel !== undefined
        ? Object.freeze({ ...captured, runtimeLabel })
        : captured,
    [captured, runtimeLabel],
  );
  const waiting = report ? null : <ComponentLoading />;
  return context ? (
    <Entry
      context={context}
      locale={locale}
      input={input}
      contribution={contribution}
      waiting={waiting}
      fallback={fallback ?? waiting}
    >
      {children}
    </Entry>
  ) : (
    (fallback ?? waiting)
  );
}

export function RenderingComponent(
  props: InstalledComponentProps &
    Omit<
      ComponentSources,
      | "agent"
      | "openRequest"
      | "views"
      | "workspaceAccess"
      | "captureAddReference"
      | "captureFocusReturn"
      | "notificationAccess"
    >,
) {
  const locale = useLocale();
  const t = useT();
  const agent = useAgent();
  const openRequest = useOpenRequest();
  const notificationAccess = useNotifications();
  const workspaceAccess = useOptionalWorkspace();
  const views = workspaceAccess?.navigation;
  const composerAccess = useOptionalComposer();
  const captureAddReference = composerAccess?.captureAddReference;
  const captureFocusReturn = composerAccess?.captureEditorFocusReturn;
  const {
    runtime,
    binding,
    lifetime,
    resources,
    workspace,
    folderVisitId,
    project,
    sessionId,
    historyId,
    process,
    file,
    message,
    block,
    toolResult,
    submitInput,
    composer,
    sessionTarget,
    component,
    compose,
    saveFile,
    placement,
  } = props;
  const runtimeLabel = useRuntimeLocationLabel(placement === "settingsPane" ? process : undefined);
  const instance = useMemo(
    () =>
      new ComponentInstance({
        runtime,
        binding,
        lifetime,
        resources,
        workspace,
        folderVisitId,
        project,
        sessionId,
        historyId,
        process,
        file,
        message,
        block,
        toolResult,
        submitInput,
        composer,
        sessionTarget,
        component,
        compose,
        saveFile,
        agent,
        openRequest,
        views,
        workspaceAccess,
        captureAddReference,
        captureFocusReturn,
        placement,
        notificationAccess,
      }),
    [
      views,
      workspaceAccess,
      runtime,
      binding,
      lifetime,
      resources,
      workspace,
      folderVisitId,
      project,
      sessionId,
      historyId,
      process,
      file,
      message,
      block,
      toolResult,
      submitInput,
      composer,
      sessionTarget,
      component,
      compose,
      saveFile,
      agent,
      openRequest,
      captureAddReference,
      captureFocusReturn,
      placement,
      notificationAccess,
    ],
  );
  // What failed for want of a connection gets another try on the next one.
  const connection = useRuntimeCatalogGeneration();
  const resetKey = useMemo(() => ({ instance, connection }), [instance, connection]);
  return (
    <ComponentBoundary
      scope={componentFailureScope(component, process)}
      fallback={props.fallback}
      resetKey={resetKey}
      report={props.report}
      onFailure={instance.retire}
      reload={props.reload}
    >
      <RenderingInstance
        {...props}
        instance={instance}
        locale={locale}
        runtimeLabel={runtimeLabel}
      />
    </ComponentBoundary>
  );
}

export type InstalledComponentProps = {
  report?: (error: unknown, diagnostics: string) => void;
  placement?: PluginClientComponent["placement"];
  reload?: () => Promise<void>;
  fallback?: ReactNode;
  entry: HostComponent;
  component: ComponentReference;
  process: RuntimeProcess;
  compose: (context: HostContext, composition: ComponentComposition) => ReactNode;
  saveFile: HostContext["saveFile"];
  input?: unknown;
  contribution?: unknown;
  children?: ReactNode;
  runtime: FlameClient;
  binding: Source | undefined;
  lifetime: ContributionScope;
  resources: AbortSignal;
};

type ComponentSources = Pick<
  InstalledComponentProps,
  | "runtime"
  | "process"
  | "binding"
  | "lifetime"
  | "resources"
  | "component"
  | "compose"
  | "saveFile"
  | "placement"
> & {
  workspace?: WorkspaceContext;
  folderVisitId?: string;
  workspaceAccess: WorkspaceAccess | null;
  project?: CapturedProject;
  sessionId?: string;
  historyId?: string;
  message?: CapturedMessage;
  block?: { id: string; identity: object };
  file?: CapturedFile;
  toolResult?: CapturedToolResult;
  submitInput?: SubmitCapturedAgentInput;
  composer?: ComposerAccess;
  sessionTarget?: CapturedSession;
  agent: Pick<
    AgentAccess,
    | "getActiveSessionId"
    | "getDraftPlace"
    | "openExistingAgentSession"
    | "subscribeRootRunSettlements"
  >;
  openRequest: ReturnType<typeof useOpenRequest>;
  views?: ViewNavigation;
  captureAddReference?: ComposerAccess["captureAddReference"];
  captureFocusReturn?: ComposerAccess["captureEditorFocusReturn"];
  notificationAccess: NotificationAccess;
};

function WorkspaceComponent(props: InstalledComponentProps) {
  const t = useT();
  const composer = useComposer();
  const sessionId = useActiveSessionId();
  const conversationKey = useConversationKey();
  const selection = useActiveSessionWorkspace();
  const { path, revision } = useWorkspaceFileFocus();
  const active = useActiveSessionProject();
  const folder = use(WorkspaceFolderContext);
  const folderVisitId = folder?.id;
  const workspaceId = folder?.workspaceId ?? resolvedWorkspaceId(selection);
  const cwd = folder?.cwd ?? resolvedWorkspaceCwd(selection);
  const focus = useMemo(
    () => (folderVisitId === undefined ? { path, revision } : undefined),
    [folderVisitId, path, revision],
  );
  const workspace = useMemo(
    () => (cwd && workspaceId ? { workspaceId, hostPath: cwd, focus } : undefined),
    [workspaceId, cwd, focus],
  );
  if (!workspace || (!folder && active.pending)) {
    return isWorkspaceResolving(selection) || active.pending ? (
      <ComponentLoading />
    ) : (
      <EmptyState icon={iconGlyph("folder")} title={t("plugins.view.selectWorkspace")} />
    );
  }
  // A workspace action must remain a return target when opening a new file focus.
  const changesAction = props.placement === "workspaceChangesAction";
  const key =
    folderVisitId ??
    (changesAction
      ? tupleKey(workspace.workspaceId, conversationKey)
      : tupleKey(workspace.workspaceId, revision.toString(), path));
  const project = folder ? undefined : active.project;
  return (
    <RenderingComponent
      key={tupleKey(key, project?.id ?? "")}
      {...props}
      workspace={workspace}
      folderVisitId={folderVisitId}
      project={project}
      sessionId={
        !folder && (changesAction || props.placement === "workspaceView")
          ? sessionId || undefined
          : undefined
      }
      composer={folder ? undefined : composer}
    />
  );
}

function ClientComponent(props: InstalledComponentProps) {
  const composer = useComposer();
  const selection = useActiveSessionWorkspace();
  const sessionId = useActiveSessionId();
  const conversationKey = useConversationKey();
  const active = useActiveSessionProject();
  const currentFolder = use(WorkspaceFolderContext);
  const folder = props.placement === "workspaceView" ? currentFolder : undefined;
  const workspaceId = folder?.workspaceId ?? resolvedWorkspaceId(selection);
  const cwd = folder?.cwd ?? resolvedWorkspaceCwd(selection);
  const workspace = useMemo<WorkspaceContext | undefined>(
    () => (cwd && workspaceId ? { workspaceId, hostPath: cwd } : undefined),
    [workspaceId, cwd],
  );
  if (!folder && active.pending) return props.report ? null : <ComponentLoading />;
  const project = folder ? undefined : active.project;
  return (
    <RenderingComponent
      key={tupleKey(folder?.id ?? conversationKey, workspaceId ?? "", project?.id ?? "")}
      {...props}
      workspace={workspace}
      project={project}
      folderVisitId={folder?.id}
      sessionId={folder ? undefined : sessionId || undefined}
      composer={folder ? undefined : composer}
    />
  );
}

/** The plan stands here while a step of it is left to do, and not before the reader agreed to it. */
export function InstalledComposerStatus(props: InstalledComponentProps) {
  const plan = useActiveSessionPlan();
  const { data: approval } = useSessionApprovalMode(useActiveSessionId() || undefined);
  const input = useMemo<ComposerStatusInput>(
    () => ({ steps: plan?.steps.map((step) => ({ ...step })) ?? [] }),
    [plan],
  );
  return (
    <NoticeTray.Row
      key={useConversationKey()}
      shown={!approval?.planOnly && input.steps.some(({ status }) => status !== "completed")}
    >
      <SessionComponent {...props} input={input} />
    </NoticeTray.Row>
  );
}

function SessionComponent(props: InstalledComponentProps) {
  const t = useT();
  const composer = useComposer();
  const sessionId = useActiveSessionId();
  const historyId = useActiveHistoryId();
  if (!sessionId) {
    return props.report ? null : (
      <EmptyState icon={iconGlyph("chat")} title={t("plugins.view.selectSession")} />
    );
  }
  if (!historyId) return props.report ? null : <ComponentLoading />;
  return (
    <RenderingComponent
      key={tupleKey(sessionId, historyId)}
      {...props}
      sessionId={sessionId}
      historyId={historyId}
      composer={composer}
    />
  );
}

export function InstalledComponent({
  scope,
  ...props
}: InstalledComponentProps & { scope: ComponentScope }) {
  switch (scope) {
    case "client":
      return <ClientComponent {...props} />;
    case "session":
      return <SessionComponent {...props} />;
    case "workspace":
      return <WorkspaceComponent {...props} />;
    case "installation":
      return <RenderingComponent {...props} />;
    // These render only from a target the host captured, never from a placement.
    case "file":
    case "toolResult":
      throw new Error("The component context scope is unsupported.");
    default:
      return scope satisfies never;
  }
}

// A renderer receives the exact accepted read; navigation never changes its data.
export function InstalledFileComponent({
  file,
  ...props
}: InstalledComponentProps & { file: CapturedFile }) {
  return <RenderingComponent {...props} file={file} />;
}

export function InstalledAssistantBlock({
  source: { sessionId, historyId, runId, itemId },
  input,
  ...props
}: InstalledComponentProps & AssistantBlockProps) {
  const submit = useSubmitCapturedAgentInput();
  const block = useMemo(
    () => ({ id: input.id, identity: input.identity }),
    [input.id, input.identity],
  );
  const message = useMemo<CapturedMessage>(
    () =>
      Object.freeze({
        sessionId,
        historyId,
        runId,
        itemId,
        role: "assistant" as const,
      }),
    [sessionId, historyId, runId, itemId],
  );
  return (
    <RenderingComponent
      {...props}
      sessionId={sessionId}
      historyId={historyId}
      message={message}
      block={block}
      input={input}
      submitInput={input.closed && input.status === "complete" ? submit : undefined}
    />
  );
}

// Settled historical results are data. No producer code or navigation is captured.
export function InstalledToolResultComponent({
  toolResult,
  ...props
}: InstalledComponentProps & { toolResult: CapturedToolResult }) {
  const submitInput = useSubmitCapturedAgentInput();

  return (
    <RenderingComponent
      {...props}
      sessionId={toolResult.sessionId}
      historyId={toolResult.historyId}
      toolResult={toolResult}
      submitInput={submitInput}
    />
  );
}

export function InstalledSessionActionComponent({
  session,
  ...props
}: InstalledComponentProps & { session: CapturedSession }) {
  return <RenderingComponent {...props} sessionTarget={session} historyId={session.historyId} />;
}
