import type { HostContext, HostComponent } from "@/features/plugins/adapters/componentContext";
import type { AssistantBlockProps } from "@/features/chat/public/assistantBlocks";
import type { Source } from "@flame/runtime-client/wire";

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
import * as stylex from "@stylexjs/stylex";
import { useLocale, useT } from "@/lib/i18n/index";
import { Refresh } from "@flame/icons/react";
import { useContentVisible, Alert, Icon, Button } from "@flame/ui";
import { usePanelHostDensity } from "@flame/ui/panel";
import { layout, space } from "@flame/ui/tokens.stylex";
import { RealmError } from "@frame/runtime/browser";
import { FailureDetails, SkeletonText } from "@/ui/index";
import { Waiting } from "@/ui/deferred";
import { failureDiagnostics } from "@/lib/diagnostics";
import {
  type CapturedFile,
  type CapturedComposer,
  type ComposerReference,
  type CapturedProject,
  type CapturedSession,
  type CapturedToolResult,
  type CapturedMessage,
  type WorkspaceContext,
  type ComponentComposition,
  type ComponentReference,
  type ComponentViews,
  type ComposerStatusInput,
  type SaveFileRequest,
} from "@flame/component-sdk";
import { useOptionalWorkspace, type WorkspaceAccess } from "@/features/workspace/public/workspace";
import { WorkspaceFolderContext } from "@/features/workspace/public/fileBrowser";
import { rememberWorkspaceViewReload } from "@/features/workspace/public/viewReloadFocus";
import { captureWorkspaceFiles } from "@/features/plugins/adapters/componentWorkspace";
import { packageId, packageScopedId } from "@/features/plugins/adapters/packages";
import {
  isWorkspaceResolving,
  resolvedWorkspaceCwd,
  resolvedWorkspaceId,
  useActiveSessionId,
  useActiveSessionWorkspace,
  useConversationKey,
} from "@/features/agent/public/session";
import { useActiveHistoryId, useActiveSessionPlan } from "@/features/agent/public/sessionMaterial";
import { tupleKey } from "@/lib/tupleKey";
import { useWorkspaceFileFocus } from "@/features/workspace/public/navigation";
import { useOpenRequest } from "@/features/workspace/public/useOpenRequest";
import { useAgent, type AgentAccess } from "@/features/agent/public/agent";
import { registerSessionReviews } from "@/features/navigation/public/sessionReviews";
import { readingColumn } from "@/features/chat/public/message/rendering";
import { useActiveSessionProject } from "@/features/projects/public/projects";
import {
  useNotifications,
  type NotificationAccess,
} from "@/features/notifications/public/notifier";
import { type FlameClient } from "@flame/runtime-client";
import { type ComponentScope, type PluginClientComponent } from "@flame/runtime-client/wire";
import { type ContributionScope } from "@/extensions/definePlugin";
import { lookupExtensionPoint } from "@/extensions/selectors/extensions";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { useRuntime, useRuntimeGeneration } from "@/features/connection/public/runtime";
import { runtimeLocationLabel } from "@/features/connection/public/runtimeLocation";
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
  createComposerSlashHintRegistration,
  createTextSelectionActionRegistration,
} from "@/features/plugins/adapters/clientCommands";
import {
  createComponentNotifications,
  createComponentSettlementSubscription,
} from "@/features/plugins/adapters/clientNotifications";
export function componentFailureScope(
  component: ComponentReference,
  generation: RuntimeConnectionGeneration,
): string {
  return `installed component\ninstallation: ${component.installationId}\nrelease: ${component.release}\ncomponent: ${component.componentId}\nruntime generation: ${generation.processGeneration}`;
}

type ComponentFailure = { kind: "render"; diagnostics?: string } | { kind: "reload_required" };
type ComponentRecoveryState = ComponentFailure | { kind: "connection" };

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
    return (
      <>
        {this.props.fallback}
        <ComponentRecovery failure={failure} reload={this.props.reload} />
      </>
    );
  }
}

const placeholderStyles = stylex.create({
  notice: { display: "flex", flexDirection: "column", gap: layout.contentGap },
  compact: { paddingInline: layout.compactGutter, paddingBlock: layout.compactGutter },
  page: { paddingBlock: space.s4 },
});

/** The host's gutters, for what stands in while the component draws nothing itself. */
function useHostGutters() {
  const density = usePanelHostDensity();
  if (density === "compact") return placeholderStyles.compact;
  return density === "page" && [readingColumn.box, readingColumn.gutter, placeholderStyles.page];
}

export function ComponentLoading() {
  const t = useT();
  const waiting = use(Waiting);
  const gutters = useHostGutters();
  return (
    waiting ?? (
      <div {...stylex.props(gutters)}>
        <SkeletonText label={t("common.loading")} />
      </div>
    )
  );
}

function ComponentRecovery({
  failure,
  reload,
}: {
  failure: ComponentRecoveryState;
  reload?: () => Promise<void>;
}) {
  const t = useT();
  const gutters = useHostGutters();
  const visible = useContentVisible();
  const runtimeStore = useRuntimeGeneration()?.storeNamespace;
  const [pending, setPending] = useState(false);
  const [reloadError, setReloadError] = useState<string>();
  const retry = async (origin: HTMLElement) => {
    if (!reload || pending) return;
    const cancelFocusReturn = rememberWorkspaceViewReload(origin, runtimeStore);
    setPending(true);
    try {
      await reload();
    } catch (error) {
      cancelFocusReturn?.();
      setReloadError(failureDiagnostics("installed component reload", error));
    } finally {
      setPending(false);
    }
  };
  const reloadRequired = failure.kind === "reload_required";
  const reloadWarning = reloadRequired && !reloadError;
  const diagnostics = [failure.kind === "render" ? failure.diagnostics : undefined, reloadError]
    .filter(Boolean)
    .join("\n\n");
  return (
    <div
      data-slot={reloadRequired && visible && reload ? "installed-component-reload" : undefined}
      {...stylex.props(placeholderStyles.notice, gutters)}
    >
      <Alert
        role={reloadWarning ? "status" : "alert"}
        status={reloadWarning ? "warning" : "danger"}
      >
        <Alert.Indicator>
          {reloadWarning ? <Icon glyph={Refresh} size="md" /> : undefined}
        </Alert.Indicator>
        <Alert.Content>
          <Alert.Description>
            {t(
              reloadRequired
                ? "packages.reloadRequired"
                : failure.kind === "render"
                  ? "packages.module.failed"
                  : "packages.module.unavailable",
            )}
          </Alert.Description>
        </Alert.Content>
        {reload && (
          <Button
            size="sm"
            variant="tertiary"
            isPending={pending}
            onClick={(event) => void retry(event.currentTarget)}
          >
            {t("packages.module.reload")}
          </Button>
        )}
      </Alert>
      {diagnostics && <FailureDetails diagnostics={diagnostics} />}
    </div>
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
  const images = composer.captureImageIntake();
  const heldId = (id: string) => packageScopedId(component.installationId, id);
  const checked = ({ label, text }: ComposerReference) => {
    if (!label.trim() || /[\r\n]/.test(label)) throw new Error("Reference label must be one line.");
    if (!text.trim()) throw new Error("Reference text is empty.");
    return { label, text };
  };
  return Object.freeze({
    addImage(file: File) {
      signal.throwIfAborted();
      if (!images.current()) return false;
      images.addFiles([file]);
      return true;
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
  | "replaceViewTarget"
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
        if (!requirements.ready || !provider)
          throw new Error("A related view requires a currently admitted plugin dependency.");
        const matches = lookupExtensionPoint(WORKSPACE_VIEW).filter(
          (entry) =>
            entry.material === material &&
            entry.release?.installationId === installationId &&
            entry.release.release === provider.release,
        );
        if (matches.length !== 1)
          throw new Error("The selected provider must offer exactly one matching workspace view.");
        navigation.openView(matches[0]!.id, { origin, target });
      }),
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
    const { captureFocusReturn, captureSessionId, openSession, openRequest } = this.sources;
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
      runtimeIdentity: this.sources.generation,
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
          const outcome = await openSession(sessionId, reading, options);
          if (outcome !== "opened" || !request) return outcome;
          if (captureSessionId() !== sessionId) return "superseded";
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
                      if (!signal.aborted && outcome === "opened")
                        context.views?.open(review.componentId, review.target, origin);
                    })
                    .catch((error: unknown) => {
                      if (!signal.aborted)
                        reportPluginError(packageId(component.installationId), "events", error);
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
  // Only client effects register commands and observe root Run settlements.
  private effectCapabilities(
    signal: AbortSignal,
    component: HostContext["component"],
  ): Pick<
    HostContext,
    | "registerCommand"
    | "registerComposerSlashHint"
    | "registerTextSelectionAction"
    | "subscribeRootRunSettlements"
  > {
    const placement = this.sources.placement;
    const commandRegistration = () =>
      createClientCommandRegistration(
        this.sources.lifetime,
        signal,
        component,
        this.sources.captureSessionId,
        this.sources.notificationAccess.messages,
      );
    if (placement !== "clientEffect" && placement !== "sharedClientEffect")
      return {
        registerCommand:
          placement === "transcriptSearch"
            ? commandRegistration()
            : () => {
                throw new Error(
                  "Client command registration requires an effect or transcript search.",
                );
              },
        registerComposerSlashHint: () => {
          throw new Error("Composer hint registration requires clientEffect placement.");
        },
        registerTextSelectionAction: () => {
          throw new Error("Text selection action registration requires clientEffect placement.");
        },
        subscribeRootRunSettlements: () => {
          throw new Error("Root run observation requires clientEffect placement.");
        },
      };
    const captureAddReference = this.sources.captureAddReference;
    return {
      registerCommand: commandRegistration(),
      registerComposerSlashHint: createComposerSlashHintRegistration(this.sources.lifetime, signal),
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
        this.sources.subscribeRootRunSettlements,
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
  reload,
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
  return context ? (
    <Entry
      context={context}
      locale={locale}
      input={input}
      contribution={contribution}
      waiting={report ? null : <ComponentLoading />}
    >
      {children}
    </Entry>
  ) : (
    <>
      {fallback}
      {!report && <ComponentRecovery failure={{ kind: "connection" }} reload={reload} />}
    </>
  );
}

export function RenderingComponent(
  props: InstalledComponentProps &
    Omit<
      ComponentSources,
      | "openSession"
      | "openRequest"
      | "views"
      | "workspaceAccess"
      | "captureSessionId"
      | "captureAddReference"
      | "captureFocusReturn"
      | "notificationAccess"
      | "subscribeRootRunSettlements"
    >,
) {
  const locale = useLocale();
  const t = useT();
  const runtimeAccess = useRuntime();
  const {
    openExistingAgentSession: openSession,
    getActiveSessionId: captureSessionId,
    subscribeRootRunSettlements,
  } = useAgent();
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
    generation,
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
  const runtimeLabel =
    placement === "settingsPane"
      ? runtimeLocationLabel(runtimeAccess, props.generation, t)
      : undefined;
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
        generation,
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
        openSession,
        openRequest,
        views,
        workspaceAccess,
        captureSessionId,
        captureAddReference,
        captureFocusReturn,
        placement,
        notificationAccess,
        subscribeRootRunSettlements,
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
      generation,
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
      openSession,
      openRequest,
      captureSessionId,
      captureAddReference,
      captureFocusReturn,
      placement,
      notificationAccess,
      subscribeRootRunSettlements,
    ],
  );
  return (
    <ComponentBoundary
      scope={componentFailureScope(component, props.generation)}
      fallback={props.fallback}
      resetKey={instance}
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
  generation: RuntimeConnectionGeneration;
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
  | "generation"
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
  openSession: AgentAccess["openExistingAgentSession"];
  openRequest: ReturnType<typeof useOpenRequest>;
  views?: ViewNavigation;
  captureSessionId: () => string | undefined;
  captureAddReference?: ComposerAccess["captureAddReference"];
  captureFocusReturn?: ComposerAccess["captureEditorFocusReturn"];
  notificationAccess: NotificationAccess;
  subscribeRootRunSettlements: AgentAccess["subscribeRootRunSettlements"];
};

function WorkspaceComponent(props: InstalledComponentProps) {
  const t = useT();
  const composer = useComposer();
  const sessionId = useActiveSessionId();
  const conversationKey = useConversationKey();
  const selection = useActiveSessionWorkspace();
  const focus = useWorkspaceFileFocus();
  const active = useActiveSessionProject();
  const folder = use(WorkspaceFolderContext);
  const folderVisitId = folder?.id;
  const workspaceId = folder?.workspaceId ?? resolvedWorkspaceId(selection);
  const cwd = folder?.cwd ?? resolvedWorkspaceCwd(selection);
  const focusPath = folder ? "" : focus.path;
  const focusRevision = folder ? 0n : focus.revision;
  const workspace = useMemo(
    () =>
      cwd && workspaceId
        ? {
            workspaceId,
            hostPath: cwd,
            focus:
              folderVisitId === undefined
                ? { path: focusPath, revision: focusRevision }
                : undefined,
          }
        : undefined,
    [workspaceId, cwd, focusPath, focusRevision, folderVisitId],
  );
  if (!workspace || (!folder && active.pending))
    return (
      <p role="status">
        {isWorkspaceResolving(selection) || active.pending
          ? t("common.loading")
          : t("packages.module.selectWorkspace")}
      </p>
    );
  // A workspace action must remain a return target when opening a new file focus.
  const changesAction = props.placement === "workspaceChangesAction";
  const key =
    folderVisitId ??
    (changesAction
      ? tupleKey(workspace.workspaceId, conversationKey)
      : tupleKey(workspace.workspaceId, focus.revision.toString(), focus.path));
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

export function InstalledComposerStatus(props: InstalledComponentProps) {
  const plan = useActiveSessionPlan();
  const input = useMemo<ComposerStatusInput>(
    () => ({ steps: plan?.steps.map((step) => ({ ...step })) ?? [] }),
    [plan],
  );
  return <SessionComponent {...props} input={input} />;
}

function SessionComponent(props: InstalledComponentProps) {
  const t = useT();
  const composer = useComposer();
  const sessionId = useActiveSessionId();
  const historyId = useActiveHistoryId();
  if (!sessionId)
    return props.placement === "composerStatus" ? null : (
      <p role="status">{t("packages.module.selectSession")}</p>
    );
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
