import { failureText } from "./errorText";
import type { ComponentLifetime } from "./operations";
import type { Translate } from "./translate";
export type { ComponentLifetime, OperationContext } from "./operations";
import type { ClientTelemetry } from "./telemetry";
export { workspaceReviewFile } from "./workspaceReview";
export { OperationFailure } from "@flame/runtime-client";
import {
  useCallback,
  useEffect,
  useEffectEvent,
  useState,
  useTransition,
  type ComponentType,
  type ReactNode,
  type SetStateAction,
} from "react";
import {
  reconnectPause,
  RpcConnectionError,
  RpcStreamError,
  type FlameClient,
  type FileComponentRuntime,
  type FileSource,
  type SessionRuntime,
  type ToolResultRuntime,
  type WorkbenchRuntime,
  type WorkspaceRuntime,
  type CatalogEvent,
} from "@flame/runtime-client";
import {
  type IconGlyph,
  type QuoteSource,
  type TextSpan,
  useContentVisible,
} from "@flame/ui";
import type {
  AppliedChange,
  CommandOutputPage,
  SearchResult,
  PlanStep,
  FileEntry,
  Locator,
  ToolID,
  ResultShape,
  Session,
  Target,
  Checkout,
  FileChange,
  Source,
  ComponentRef,
  ComponentResource,
  WatchRuntimeRequest,
  Topic,
} from "@flame/runtime-client/wire";
export type {
  ClientTelemetry,
  TelemetrySnapshot,
  TelemetryAttributes,
  SpanRow,
  MetricRow,
  LogRow,
} from "./telemetry";
export { mutationSettlementIsUnknown } from "@flame/runtime-client";
export { isErrorType } from "@flame/runtime-client";
export { modelKey, modelOptions, type ModelRef } from "./modelOptions";
export { failureText, problemText } from "./errorText";
export { SnapshotStatus } from "./snapshotStatus";
export {
  CommandStatus,
  ResultCheck,
  confirmationIssue,
  isVersionConflict,
  type Remedy,
} from "./commandStatus";
export { settingsAction } from "./settingsAction";
export { CursorPager } from "./cursorPager";
export { useKeptState, useKeptRecords, type KeptStateIssue } from "./keptState";
export { KeptStateNotice } from "./keptStateNotice";
export { CommandActivity } from "./commandActivity";
export { useCommands, useOriginalCommand } from "./commands";
export { bindOperations } from "./operations";
export {
  codeLabels,
  createTranslator,
  HostWordings,
  imageLabels,
  importLabels,
  localizedText,
  pageLabels,
  useTranslator,
  type Catalog,
  type Translate,
} from "./translate";

// The active Session's Project. Project-scoped plugins key their records on it
// rather than on the Session's folder.
export interface CapturedProject {
  readonly id: string;
  readonly name: string;
}

export interface WorkspaceContext {
  readonly workspaceId: string;
  readonly hostPath: string;
  readonly focus?: Readonly<{ path: string; revision: bigint }>;
}

export type DirectoryEntry = Readonly<
  Pick<FileEntry, "path" | "kind"> & { name: string }
>;

export interface WorkspaceDirectory {
  readonly pages?: readonly {
    readonly items: readonly DirectoryEntry[];
    readonly budgetExhausted: boolean;
  }[];
  readonly isPending: boolean;
  readonly isFetching: boolean;
  readonly isFetchingNextPage: boolean;
  readonly hasNextPage: boolean;
  readonly isError: boolean;
  readonly isFetchNextPageError: boolean;
  readonly error: unknown;
  fetchNextPage(): Promise<unknown>;
  refetch(): Promise<unknown>;
}

export interface BrowserPreviewState {
  readonly url: string;
  readonly title: string;
  readonly loading: boolean;
  readonly back: boolean;
  readonly forward: boolean;
  readonly error?: string;
  readonly selection?: string;
  readonly screenshot?: string;
  readonly found?: boolean;
  readonly focusAddress?: boolean;
}

export type OpenBrowserPreview = (
  viewport: HTMLElement,
  signal: AbortSignal,
  update: (
    state:
      BrowserPreviewState | { readonly closed: true; readonly error: string },
  ) => void,
) => Promise<BrowserPreview>;

export interface BrowserPreview {
  perform(
    action: "back" | "forward" | "reload" | "stop" | "selection" | "screenshot",
  ): Promise<void>;
  perform(action: "navigate" | "find", value: string): Promise<void>;
}

export interface WorkspaceFileSearch {
  /** The best match first. The last answer stays until the next one is here. */
  readonly paths?: readonly string[];
  readonly isPending: boolean;
  readonly error: unknown;
  refetch(): Promise<unknown>;
}

export interface CapturedWorkspaceFiles {
  useDirectory(path: string, visible: boolean): WorkspaceDirectory;
  // Finds the files whose path has every word of the query.
  useSearch(query: string): WorkspaceFileSearch;
  useChanges(): readonly Readonly<FileChange>[] | undefined;
  refreshChanges(): void;
  useNavigation(): {
    readonly expandedDirs: readonly string[];
    readonly lastFilePath: string | null;
  };
  setExpandedDirs(paths: readonly string[]): void;
  // Return true once the source takes focus, including while its file row loads.
  open(
    path: string,
    origin: HTMLElement,
    restoreFocus?: () => boolean,
    line?: number,
  ): void;
  readonly reveal?: (path: string) => Promise<void>;
  readonly openBrowserPreview?: OpenBrowserPreview;
  readonly openTerminal?: () => Promise<void>;
}

export interface CapturedFile {
  readonly source: FileSource;
  readonly path: string;
  readonly content: string;
  readonly startLine: number;
  readonly totalLines: number;
  readonly truncated: boolean;
}

export interface WorkspaceChangesActionInput {
  readonly changes: readonly Readonly<FileChange>[];
  openView(origin?: HTMLElement): void;
}

export interface SessionSummaryInput {
  readonly checkout?: Readonly<Checkout>;
}

export type RecordedFileChange = Readonly<AppliedChange>;

type Snapshot<T> = { readonly [Key in keyof T]: Snapshot<T[Key]> };

/** Recorded input and output for a mounted Tool card, independent of the live session. */
export interface CapturedToolResult {
  readonly sessionId: string;
  readonly historyId: string;
  readonly source?: Snapshot<ToolID>;
  readonly id: string;
  readonly runId: string;
  readonly name: string;
  readonly fn: string;
  readonly fnKind?: "path" | "prose";
  /** The submitted arguments, also when the owner revised them. */
  readonly args: Readonly<Record<string, unknown>>;
  /** The complete arguments the owner approved instead. */
  readonly editedArgs?: Readonly<Record<string, unknown>>;
  /** `unknown` may have taken effect. */
  readonly status: "running" | "ok" | "err" | "unknown" | "canceled" | "denied";
  readonly resultShape?: ResultShape;
  readonly changes?: readonly RecordedFileChange[];
  readonly search?: Snapshot<SearchResult>;
  readonly lines?: number;
  readonly exitCode?: number;
  readonly outputPage?: Readonly<CommandOutputPage>;
  /** Text is literal, including JSON-looking text. Structured values keep their JSON types. */
  readonly result?: unknown;
  readonly command?: string;
  readonly range?: Readonly<{ start: number; end: number }>;
  readonly durationMillis?: number;
  readonly approvalDecision?: "allow" | "deny";
}

export interface AssistantBlockInput {
  /** Opaque weak key for this fence across mounts in the same transcript. */
  readonly identity: object;
  /** Stable within the originating message, including the transition from preview to history. */
  readonly id: string;
  readonly language: string;
  /** Exact fence body received so far, without provisional Markdown delimiters. */
  readonly text: string;
  readonly status: "running" | "complete" | "incomplete";
  readonly closed: boolean;
}

export interface CapturedMessage {
  readonly historyId: string;
  readonly evidenceDigest?: string;
  readonly sessionId: string;
  readonly itemId: string;
  readonly runId?: string;
  readonly role: "user" | "assistant" | "system";
}

export type CapturedSession = Readonly<
  Pick<Session, "id" | "historyId" | "version" | "title">
>;

export interface SessionActionInput {
  readonly cancelLabel: string;
  readonly closeLabel: string;
  close(): void;
}

export interface MessageActionInput {
  readonly annotationCount: string;
}

export interface InteractionInput {
  readonly action: string;
  readonly payloadJSON: string;
}

export type InteractionSubmission =
  | {
      readonly status: "accepted";
      readonly sessionId: string;
      readonly runId: string;
      readonly userItemId: string;
    }
  | {
      readonly status: "retired";
      readonly sessionId: string;
      readonly runId: string;
      readonly userItemId?: string;
    }
  | {
      readonly status: "unknown";
      readonly idempotencyKey: string;
      recover(): Promise<InteractionSubmission>;
    };

export type InteractionResolution =
  | { readonly status: "accepted" | "retired" }
  | { readonly status: "failed"; readonly error: unknown };

export interface CapturedInteraction {
  readonly source: Readonly<{
    runId: string;
    itemId: string;
    blockId?: string;
  }>;
  /** Pending Agent input for this source, observed through the current mount. */
  pending():
    | { readonly status: "observing" }
    | Extract<InteractionSubmission, { status: "unknown" }>
    | undefined;
  subscribe(listener: (resolution?: InteractionResolution) => void): () => void;
  submit(input: InteractionInput): Promise<InteractionSubmission>;
}

export interface ComposerReference {
  /** One line naming what the user pointed at. */
  readonly label: string;
  /** What the model receives: the exact object, version and position. */
  readonly text: string;
}

/**
 * The Composer draft current when the context was captured. Adding to it takes
 * the user there, also from a dialog that closes with the same command. They
 * still own sending it. False when another Session's draft has replaced it.
 */
export interface CapturedComposer {
  addReference(reference: ComposerReference): boolean;
  addImage?(file: File): boolean;
  readonly references?: HeldReferences;
}

// References a component keeps current while the user is still working on them.
// Unlike an added one, a held reference changes without taking the user to the
// Composer. It waits in the draft until it is sent or either side takes it out.
export interface HeldReferences {
  /** Adds the reference, or updates the one put under this ID. */
  put(id: string, reference: ComposerReference): boolean;
  remove(id: string): void;
  has(id: string): boolean;
  subscribe(listener: () => void): () => void;
}

export interface SaveFileRequest {
  /** Suggested basename only; the host owns the actual destination. */
  readonly filename: string;
  readonly mime: string;
  /** The host captures these exact bytes synchronously when saving is admitted. */
  readonly bytes: Uint8Array;
}

/** Browser download dispatch is distinct from a completed native write. */
export type FileSaveResult = "requested" | "saved" | "canceled";

/** A command field edited before its handler became available. */
export interface ClientCommandInput {
  readonly value: string;
  readonly selectionStart: number;
  readonly selectionEnd: number;
  readonly selectionDirection: "forward" | "backward" | "none";
  restoreFocus(): boolean;
}

export interface ClientCommandInvocation {
  readonly sessionId?: string;
  /** The folder selected on the new Session page, captured before opening a picker. */
  readonly draftWorkspaceId?: string;
  readonly signal: AbortSignal;
  readonly initialInput?: ClientCommandInput;
  pickTextFile(accept: string): Promise<string | null>;
}

export interface ClientCommand {
  readonly id: string;
  readonly label: string;
  readonly combo?: string;
  run(
    invocation: ClientCommandInvocation,
  ): void | string | Promise<void | string>;
}

export interface ComposerSlashInvocation {
  /** The text after the command. */
  readonly args: string;
  readonly hasAttachments: boolean;
  /** Empties the Composer, which keeps the draft until then. */
  accept(): void;
}

export interface ComposerSlashCommand {
  readonly command: string;
  readonly description: string;
  // Usable with no prior conversation; an empty Session may offer it as a start.
  readonly starter?: boolean;
  /** Carries the command out. Without it, the text goes to the model. */
  run?(invocation: ComposerSlashInvocation): void | Promise<void>;
}

/** A message that contains the words of a search. */
export interface FoundMessage {
  readonly sessionId: string;
  readonly itemId: string;
  readonly sentAt: string;
  /** The passage with the words, on one line. */
  readonly excerpt: string;
  readonly found: readonly TextSpan[];
}

export interface FoundMessages {
  readonly messages: readonly FoundMessage[];
  /** Some Sessions could not be searched yet. */
  readonly incomplete?: boolean;
}

export interface TextSelectionInvocation {
  readonly text: string;
  readonly source:
    | Exclude<QuoteSource, { kind: "file" }>
    | { readonly kind: "file"; readonly reference: string };
  readonly composer: CapturedComposer;
}

export interface TextSelectionAction {
  readonly id: string;
  readonly label: string;
  readonly glyph: IconGlyph;
  readonly combo?: string;
  run(invocation: TextSelectionInvocation): void;
}

export interface TranscriptRailMessage {
  readonly id: string;
  readonly role: string | null;
  readonly createdAt?: string;
  readonly text: readonly string[];
}

export interface TranscriptRailLayout {
  readonly positions: readonly { readonly id: string; readonly top: number }[];
  readonly scroll: number;
  readonly viewportLength: number;
  readonly contentLength: number;
}

export interface ComposerStatusInput {
  readonly steps: readonly Readonly<PlanStep>[];
}

export interface TranscriptRailInput {
  readonly messages: readonly TranscriptRailMessage[];
  readonly navigation: {
    readLayout(itemIds: readonly string[]): TranscriptRailLayout;
    subscribeLayout(listener: () => void): () => void;
    reveal(itemId: string, options?: { instant: boolean }): void;
  };
}

export interface TranscriptSearchInput {
  readonly scrollport: HTMLElement;
  readonly messageSelector: string;
  readonly closeLabel: string;
  presentationOf(element: Element): "assistive" | "action" | undefined;
  isDiagramText(element: Element): element is SVGTextElement;
  requestComplete(hasSearchAnchor?: () => boolean): () => void;
  indexOf(node: Node): number | undefined;
  hold(node: Node): void;
  expandFold(element: HTMLElement, range?: Range): boolean;
  reveal(
    node: Node,
    bounds: Readonly<{ top: number; bottom: number; centerY?: number }>,
    options: Readonly<{ center: boolean; animated: boolean; targetY?: number }>,
  ): void;
  prefersAnimatedReveal(): boolean;
}

export interface CustomThemeColors {
  readonly bg: string;
  readonly fg: string;
}

export interface CustomThemeEditorInput {
  readonly colors: CustomThemeColors;
  readonly defaults: CustomThemeColors;
  readonly minimumContrast: number;
  preview(
    colors: CustomThemeColors,
  ): Readonly<{ ratio: number; readable: boolean }>;
  apply(colors: CustomThemeColors): boolean;
}

export interface GoalEditorInput {
  readonly goalId: string;
  readonly version: string;
  readonly objective: string;
  readonly disabled: boolean;
  registerOpen(open: () => void): () => void;
  save(objective: string): Promise<void>;
}

export interface RootRunSettlement {
  readonly sessionId: string;
  readonly status: "needsInput" | "finished" | "error" | "canceled";
  readonly errorMessage: string | null;
  readonly outcomeUnconfirmed?: true;
}

import type { NotificationAuthorization } from "./notificationAuthorization";
export type { NotificationAuthorization } from "./notificationAuthorization";

export interface ComponentNotification {
  readonly id: string;
  readonly sessionId: string;
  readonly title: string;
  readonly body: string;
}

export interface SystemNotificationChannel {
  readonly applicationName: string;
  authorization(): NotificationAuthorization;
  subscribe(listener: () => void): () => void;
  refreshAuthorization(): Promise<NotificationAuthorization>;
  requestAuthorization(): Promise<NotificationAuthorization>;
  send(notification: ComponentNotification): Promise<boolean>;
}

export type ComponentSessionOpenOutcome = "opened" | "missing" | "superseded";
export interface ComponentSessionOpenOptions {
  readonly refreshHistory?: boolean;
  readonly request?: {
    readonly itemId: string;
    readonly childRunId: string | null;
  };
}

export interface SessionReview {
  readonly id: string;
  readonly sessionId: string;
  readonly title: string;
  readonly componentId: string;
  readonly target: string;
}

export type ComponentContext = ComponentLifetime & {
  readonly component: Readonly<ComponentReference>;
};

type Presentation = ComponentContext & {
  readonly runtimeIdentity: object;
  readonly binding?: Readonly<Source>;
  readonly views?: ComponentViews;
};

export type WorkbenchContext = Presentation & {
  readonly runtime: WorkbenchRuntime;
  readonly runtimeLabel?: string;
  readonly historyId?: string;
  readonly composer?: CapturedComposer;
  readonly telemetry: ClientTelemetry;
  readonly workspace?: Readonly<WorkspaceContext>;
  readonly workspaceFiles?: CapturedWorkspaceFiles;
  readonly project?: Readonly<CapturedProject>;
  readonly sessionId?: string;
  readonly sessionTarget?: CapturedSession;
  readonly openSession?: (
    sessionId: string,
    options?: ComponentSessionOpenOptions,
  ) => Promise<ComponentSessionOpenOutcome>;
  // Client effects supply the pending versions their own reader can open.
  registerSessionReviews?(reviews: readonly SessionReview[]): () => void;
  readonly captureFocusReturn?: (origin: HTMLElement) => (() => void) | null;
  // Client effects and transcript searches register commands. IDs belong to
  // the installed component. Dispatch captures the current
  // Session or draft folder before asynchronous work; withdrawal refuses new dispatches.
  registerCommand(command: ClientCommand): () => void;
  registerComposerSlashCommand(command: ComposerSlashCommand): () => void;
  // One client effect finds the messages of the workbench search. The Host names
  // their Sessions and opens them.
  registerMessageSearch(
    search: (query: string, signal: AbortSignal) => Promise<FoundMessages>,
  ): () => void;
  registerTextSelectionAction(action: TextSelectionAction): () => void;
  // Client effects observe the Host's settled root-run facts. The captured
  // lifetime joins callbacks and refuses new observations after withdrawal.
  subscribeRootRunSettlements(
    listener: (
      settlement: RootRunSettlement,
      signal: AbortSignal,
    ) => void | Promise<void>,
  ): () => void;
  readonly notifications: SystemNotificationChannel;
  // Accepted saves are joined by this captured lifetime. They do not change any
  // plugin delivery, revision or approval fact; the host only owns file transfer.
  saveFile(request: SaveFileRequest): Promise<FileSaveResult>;
  compose(composition: ComponentComposition): ReactNode;
};

export type SessionComponentContext = Presentation & {
  readonly runtime: SessionRuntime;
  readonly sessionId: string;
  readonly historyId: string;
  readonly sessionTarget?: CapturedSession;
  readonly message?: CapturedMessage;
  readonly interaction?: CapturedInteraction;
  readonly captureFocusReturn?: (origin: HTMLElement) => (() => void) | null;
  registerCommand(command: ClientCommand): () => void;
  // Composer toolbars register the slash commands of their Session.
  registerComposerSlashCommand(command: ComposerSlashCommand): () => void;
  saveFile(request: SaveFileRequest): Promise<FileSaveResult>;
  compose(composition: ComponentComposition): ReactNode;
};

export type ToolResultComponentContext = Presentation & {
  readonly runtime: ToolResultRuntime;
  readonly toolResult: Readonly<CapturedToolResult>;
  readonly interaction?: CapturedInteraction;
};

export type WorkspaceComponentContext<Resources extends ComponentResource> =
  Presentation & {
    readonly workspace: Readonly<WorkspaceContext>;
    readonly sessionId?: string;
    readonly runtime: WorkspaceRuntime<Resources>;
  } & ("files" extends Resources
      ? {
          readonly workspaceFiles?: Omit<
            CapturedWorkspaceFiles,
            "refreshChanges" | "useChanges" | "openTerminal"
          >;
        }
      : {}) &
    ("changes" extends Resources
      ? {
          readonly composer?: CapturedComposer;
          readonly workspaceFiles?: Pick<
            CapturedWorkspaceFiles,
            "refreshChanges" | "useChanges" | "openTerminal" | "open"
          >;
        }
      : {}) &
    ("taskSessions" extends Resources
      ? {
          readonly project?: Readonly<CapturedProject>;
          readonly openTaskSession?: (
            workspaceId: string,
            sessionId: string,
          ) => Promise<ComponentSessionOpenOutcome>;
        }
      : {});

// A plugin opens and links its own workspace views. A target addresses an
// object inside a view in terms only that view's component interprets; the
// host owns the URL that carries it.
export interface ComponentViews {
  open(componentId: string, target?: string, origin?: HTMLElement): void;
  replaceTarget?(target: string | null): void;
  /**
   * Puts the caret into the field where the work in this view begins, whenever
   * the reader opens the view. Returns what ends this.
   */
  focusWhenOpened(field: HTMLElement): () => void;
  href(componentId: string, target?: string): string;
  /** Undefined when the host cannot share the complete target. */
  reference(componentId: string, target: string): string | undefined;
  // Only an inspection of the given opened target can supply a task source.
  taskReference?(
    componentId: string,
    target: string,
    openedTarget: string,
  ): string | undefined;
  openRelatedMaterial?(
    dependency: string,
    installationId: string,
    material: string,
    target?: string,
    origin?: HTMLElement,
  ): Promise<void>;
  /**
   * Opens this "plugin" among the others, its own "configuration", or the page with the
   * named `settingsIntent`, such as "model-providers" or "connection".
   */
  openSettings(page: string, origin?: HTMLElement): void;
  // Each target this component's view is shown with, the current one first.
  subscribeTarget(listener: (target: string) => void): () => void;
}

export type ComponentReference = Readonly<Omit<ComponentRef, "contextDigest">>;

export interface ComponentComposition {
  readonly pointId: string;
  readonly target: Target;
  readonly attributes: unknown;
  readonly order?: readonly Source[];
  readonly input?: unknown;
  readonly children?: ReactNode;
}

export interface ComponentValue<Props = unknown> {
  readonly component: string;
  readonly props?: Props;
}

export interface FileComponentProps {
  readonly context: ComponentContext & {
    readonly file: Readonly<CapturedFile>;
    readonly runtime: FileComponentRuntime;
  };
  readonly locale: string;
}

export interface PluginComponentProps<
  Input = unknown,
  Props = unknown,
  Context = WorkbenchContext,
> {
  context: Context;
  locale: string;
  input?: Input;
  contribution?: Props;
  children?: ReactNode;
}

export type SessionComponentProps<
  Input = unknown,
  Props = unknown,
> = PluginComponentProps<Input, Props, SessionComponentContext>;

export type ToolResultComponentProps = PluginComponentProps<
  unknown,
  unknown,
  ToolResultComponentContext
>;

export type WorkspaceComponentProps<
  Resources extends ComponentResource,
  Input = unknown,
> = PluginComponentProps<Input, unknown, WorkspaceComponentContext<Resources>>;

export type PluginComponent<
  Input = unknown,
  Props = unknown,
  Context = WorkbenchContext,
> = ComponentType<PluginComponentProps<Input, Props, Context>>;

export interface ComponentSource {
  readonly runtimeIdentity: object;
  readonly component: Readonly<ComponentReference>;
  readonly signal: AbortSignal;
}

export interface ComponentDefinition<
  Input = unknown,
  Props = unknown,
  Context = WorkbenchContext,
> {
  readonly kind: "flame.component.source";
  create(source: ComponentSource): PluginComponent<Input, Props, Context>;
}

export function defineComponent<
  Input = unknown,
  Props = unknown,
  Context = WorkbenchContext,
>(
  create: ComponentDefinition<Input, Props, Context>["create"],
): ComponentDefinition<Input, Props, Context> {
  return Object.freeze({ kind: "flame.component.source", create });
}

export function isComponentDefinition(
  value: unknown,
): value is ComponentDefinition {
  return (
    typeof value === "object" &&
    value !== null &&
    "kind" in value &&
    value.kind === "flame.component.source" &&
    "create" in value &&
    typeof value.create === "function"
  );
}

const lifetimeKeys = new WeakMap<AbortSignal, string>();

/** A React key for a view that has to start anew with each lifetime. */
export function lifetimeKey({
  signal,
}: Pick<ComponentLifetime, "signal">): string {
  let key = lifetimeKeys.get(signal);
  if (key === undefined) {
    key = crypto.randomUUID();
    lifetimeKeys.set(signal, key);
  }
  return key;
}

// A retired callback must not overwrite state from another capture or subject.
export function useContextState<T>(
  context: Pick<ComponentLifetime, "signal">,
  subject?: string,
): readonly [T | undefined, (next: SetStateAction<T | undefined>) => void] {
  const { signal } = context;
  const [state, setState] = useState({
    signal,
    subject,
    value: undefined as T | undefined,
  });
  const set = useCallback(
    (next: SetStateAction<T | undefined>) =>
      setState((previous) => {
        if (
          previous.signal !== signal ||
          previous.subject !== subject ||
          signal.aborted
        ) {
          return previous;
        }
        return {
          ...previous,
          value:
            typeof next === "function"
              ? (next as (current: T | undefined) => T | undefined)(
                  previous.value,
                )
              : next,
        };
      }),
    [signal, subject],
  );
  if (state.signal !== signal || state.subject !== subject) {
    setState({ signal, subject, value: undefined });
    return [undefined, set];
  }
  return [state.value, set];
}

// A later choice that supersedes this one needs no words, so only a deleted
// Session or a failure leaves some, until the next attempt.
export function useSessionOpener(
  context: Pick<WorkbenchContext, "openSession" | "signal">,
  t: Translate,
) {
  const { openSession } = context;
  const [opening, startOpening] = useTransition();
  const [failure, setFailure] = useContextState<{
    readonly sessionId: string;
    readonly error?: unknown;
  }>(context);
  const open =
    openSession &&
    ((sessionId: string, options?: ComponentSessionOpenOptions) =>
      startOpening(async () => {
        setFailure(undefined);
        try {
          if ((await openSession(sessionId, options)) === "missing") {
            setFailure({ sessionId });
          }
        } catch (error) {
          setFailure({ sessionId, error });
        }
      }));
  return {
    open,
    opening,
    failure: failure && {
      sessionId: failure.sessionId,
      text: failure.error
        ? failureText(failure.error, t)
        : t("common.sessionMissing"),
    },
  };
}

export function contributionTopic(
  context: Pick<Presentation, "binding">,
): Topic {
  if (!context.binding) {
    throw new Error("Contribution observation requires a bound source");
  }
  return { name: "contribution", source: context.binding };
}

type TopicSource = { runtime: Pick<FlameClient["runtime"], "watch"> };

async function watchOnce(
  runtime: TopicSource,
  request: WatchRuntimeRequest,
  signal: AbortSignal,
  changed: (event?: CatalogEvent) => void,
): Promise<void> {
  const subscription = await runtime.runtime.watch(request, signal);
  const events = subscription.events[Symbol.asyncIterator]();
  try {
    if (signal.aborted) return;
    changed();
    while (!signal.aborted) {
      const event = await events.next();
      if (signal.aborted) return;
      if (event.done) {
        throw new RpcConnectionError("Runtime observation ended unexpectedly");
      }
      changed(event.value);
    }
  } finally {
    await events.return?.();
  }
}

// Follows something that never ends of itself until the signal aborts. A lost
// connection is reported and made again; any other failure rejects. Say that the
// connection is live whenever it delivers, so that the next loss is met at once.
export async function keepConnected(
  connect: (live: () => void) => Promise<unknown>,
  signal: AbortSignal,
  lost?: () => void,
): Promise<void> {
  let failures = 0;
  while (!signal.aborted) {
    try {
      await connect(() => {
        failures = 0;
      });
    } catch (error) {
      const reconnect =
        signal.aborted ||
        error instanceof RpcConnectionError ||
        (error instanceof RpcStreamError && error.reconnect);
      if (!reconnect) throw error;
    }
    if (signal.aborted) return;
    lost?.();
    await reconnectPause(failures++, signal);
  }
}

// Calls changed once the subscription is live, so a reader catches up on what
// happened before it subscribed, and again on every event of the subscribed
// topics or a resync. That call has no event. A connection made again starts
// over with such a call.
export function watchRuntimeTopics(
  runtime: TopicSource,
  request: WatchRuntimeRequest,
  signal: AbortSignal,
  changed: (event?: CatalogEvent) => void,
  lost?: () => void,
): Promise<void> {
  const captured = structuredClone(request);
  return keepConnected(
    (live) =>
      watchOnce(runtime, captured, signal, (event) => {
        live();
        changed(event);
      }),
    signal,
    lost,
  );
}

// A readable catalog can still show a snapshot when live updates are unavailable.
// Subscribe before the first read so a change during that read cannot be missed.
export function observeRuntimeSnapshot(
  context: ComponentLifetime & {
    readonly runtime: TopicSource;
  },
  request: WatchRuntimeRequest,
  read: (signal: AbortSignal, event?: CatalogEvent) => void,
  failed: (error: unknown) => void,
): () => void {
  const controller = new AbortController();
  const signal = AbortSignal.any([context.signal, controller.signal]);
  let started = false;
  const next = (event?: CatalogEvent) => {
    started = true;
    read(signal, event);
  };
  const readUnwatched = () => {
    if (!started) next();
  };
  void context
    .track(() =>
      watchRuntimeTopics(context.runtime, request, signal, next, readUnwatched),
    )
    .catch((error) => {
      if (signal.aborted) return;
      readUnwatched();
      failed(error);
    });
  return () => controller.abort();
}

// A new subject starts empty. Refreshes keep the last value of the same subject.
// Finish each read before handling changes that arrived while it ran.
// A hidden view holds no subscription and catches up when it is shown again.
export function useRuntimeSnapshot<T>(
  context: Parameters<typeof observeRuntimeSnapshot>[0],
  topics: readonly Topic[],
  read: (signal: AbortSignal, previous?: T) => Promise<T>,
  {
    subject,
    refreshOn,
  }: { subject?: string; refreshOn?: string | number | boolean } = {},
) {
  const [state, setState] = useContextState<{
    readonly value?: T;
    readonly loading: boolean;
    readonly unread?: unknown;
    readonly unwatched?: unknown;
  }>(context, subject);
  const [attempt, setAttempt] = useState(0);
  const visible = useContentVisible();
  const displayed = useEffectEvent(() => state?.value);
  const latest = useEffectEvent(read);
  const watched = JSON.stringify(topics);
  useEffect(() => {
    if (!visible) return;
    let previous = displayed();
    let reading = false;
    let changed = false;
    const refresh = async (signal: AbortSignal) => {
      do {
        changed = false;
        let unread: unknown;
        try {
          previous = await context.track(() => latest(signal, previous));
        } catch (error) {
          unread = error;
        }
        if (signal.aborted) return;
        const settled = { value: previous, unread, loading: changed };
        setState((current) => ({
          ...settled,
          unwatched: current?.unwatched,
        }));
      } while (changed);
      reading = false;
    };
    const begin = (signal: AbortSignal) => {
      if (reading) {
        changed = true;
        return;
      }
      reading = true;
      setState((current) => ({ ...current, loading: true }));
      void refresh(signal);
    };
    setState((current) => ({
      ...current,
      loading: true,
      unwatched: undefined,
    }));
    const topics = JSON.parse(watched) as Topic[];
    if (topics.length) {
      return observeRuntimeSnapshot(context, { topics }, begin, (error) =>
        setState((current) => ({
          loading: false,
          ...current,
          unwatched: error,
        })),
      );
    }
    const once = new AbortController();
    begin(AbortSignal.any([context.signal, once.signal]));
    return () => once.abort();
  }, [context, watched, subject, refreshOn, attempt, visible, setState]);
  return {
    value: state?.value,
    loading: state?.loading ?? true,
    error: state?.unread ?? state?.unwatched,
    reload: () => setAttempt((current) => current + 1),
  };
}

/** A folder as chosen by the user. A known ID keeps the choice bound to that workspace. */
export interface FolderSelection {
  readonly hostPath: string;
  readonly workspaceId?: string;
}

/** Compare selections without treating a replacement at the same path as the original. */
export function sameFolder(a: FolderSelection, b: FolderSelection) {
  if (a.workspaceId || b.workspaceId) return a.workspaceId === b.workspaceId;
  return a.hostPath === b.hostPath;
}

/** Address the selected workspace, a path entered by hand, or the default folder. */
export function folderLocator(folder: FolderSelection): Locator {
  if (folder.workspaceId) return { kind: "root", rootId: folder.workspaceId };
  const path = folder.hostPath.trim();
  return path ? { kind: "hostPath", path } : { kind: "default" };
}

/** Offer ready local workspaces and capture their IDs when the user selects a path. */
export function useLocalFolders(context: WorkbenchContext) {
  const folders = useRuntimeSnapshot(
    context,
    [{ name: "workspaces" }],
    async (signal) => {
      const available = await context.runtime.workspaces
        .list({}, signal)
        .autoPagingToArray();
      return available.flatMap(({ id, kind, state, root }) =>
        kind === "local" && state === "ready" && root.hostPath
          ? [{ workspaceId: id, hostPath: root.hostPath }]
          : [],
      );
    },
  );
  return {
    paths: folders.value?.map(({ hostPath }) => hostPath),
    select(hostPath: string): FolderSelection {
      return (
        folders.value?.find((folder) => folder.hostPath === hostPath) ?? {
          hostPath,
        }
      );
    },
  };
}
