export interface DockTabPosition {
  position: number;
  total: number;
}

export interface WorkspaceFileIntent {
  readonly path: string;
  /** The line to go to, counted from 1, or 0 for the start of the file. */
  readonly line: number;
  /** The last of the lines the file is opened for. */
  readonly endLine?: number;
  readonly expectedSha256?: string;
}

interface WorkspaceFileOpen {
  origin?: HTMLElement;
  restoreOrigin?: () => boolean;
  endLine?: number;
  expectedSha256?: string;
  folderVisitId?: string;
}

export interface WorkspaceFolderVisit {
  readonly id: string;
  readonly browserId: string;
  readonly workspaceId: string;
  readonly cwd: string;
  readonly projectId: string;
}

export type WorkspaceFileMode = "source" | "rendered";

/** Where reading stopped. The reader records it without publishing every scroll. */
export interface WorkspaceFilePlace {
  /** Only the reader that recorded the anchor can return to it. */
  source?: { readonly firstLine: number; readonly anchor: unknown };
  rendered?: number;
}

export interface WorkspaceFileViewer {
  readonly intent: WorkspaceFileIntent;
  readonly mode?: WorkspaceFileMode;
  /** The line the text starts at when one read cannot hold the whole file. */
  readonly from?: number;
  readonly place: WorkspaceFilePlace;
}

export interface WorkspaceFileReader {
  readonly viewer: WorkspaceFileViewer;
  readonly pinned: boolean;
}

/** Inspection history uses this instance until the tab closes. */
export interface WorkspaceDockTab {
  readonly viewId: string;
}

export interface DockViewAddress {
  readonly target: string | null;
  readonly source: string | null;
}

type WorkspaceInspectionSource =
  | { readonly kind: "main"; readonly viewId: string }
  | { readonly kind: "dock"; readonly tab: WorkspaceDockTab | null }
  | { readonly kind: "conversation" };

export interface WorkspaceInspection {
  readonly viewId: string;
  readonly origin: HTMLElement;
  readonly restoreOrigin?: () => boolean;
  readonly activeElement: Element | null;
  readonly returnSource: WorkspaceInspectionSource;
  readonly returnTarget: string | null;
  readonly returnLinkSource: string | null;
  readonly taskSource?: { readonly target: string; readonly href: string };
  readonly returnSubagentRunId: string | null;
  readonly returnFileViewer: WorkspaceFileViewer | null;
  readonly previous: WorkspaceInspection | null;
}

export type WorkspaceDockPresentation = "dock" | "when-narrow";

export interface WorkspaceViewOpen {
  origin?: HTMLElement;
  target?: string | null;
  source?: string | null;
  placement?: "main" | "dock";
}

export interface WorkspaceViewMemory {
  expandedDirs: readonly string[];
  lastFilePath: string | null;
}

export interface WorkspaceFileFocusSnapshot {
  readonly path: string;
  readonly revision: bigint;
}

/** The width of a panel in pixels, or null for the one it comes with. */
export interface WorkspacePanelWidth {
  width: number | null;
  save(width: number | null): void;
}

export interface WorkspaceDrawer {
  compact: boolean;
  collapsed: boolean;
  setOpen(open: boolean): void;
}

export interface WorkspaceDockSnapshot {
  open: boolean;
  /** The Dock's tab takes the conversation's room as well. */
  filling: boolean;
  tabs: readonly WorkspaceDockTab[];
  fileReaders: ReadonlyMap<string, WorkspaceFileReader>;
  activeViewId: string | null;
  reading: boolean;
}

export interface WorkspaceNavigationPort {
  useActiveViewId(): string | null;
  /** Whether the window shows the Session rather than a view of its own. */
  useSessionShown(): boolean;
  useDock(): WorkspaceDockSnapshot;
  useInspection(): WorkspaceInspection | null;
  useMaterialLinkSource(): string | null;
  returnFromInspection(inspection: WorkspaceInspection): boolean;
  useFileFocus(): WorkspaceFileFocusSnapshot;
  useSubagentRunId(): string | null;
  /** The subagent whose page shows right now. The panel remembers its page while it is out of sight. */
  useShownSubagentRunId(): string | null;
  openSubagentRun(runId: string | null, origin?: HTMLElement): void;
  useFileViewer(viewId: string, folderVisitId?: string): WorkspaceFileViewer | null;
  useViewMemory(folderVisitId?: string): WorkspaceViewMemory;
  remember(change: Partial<WorkspaceViewMemory>, folderVisitId?: string): void;
  openFolder(
    browserId: string,
    location: Pick<WorkspaceFolderVisit, "cwd" | "workspaceId">,
    projectId: string,
    origin: HTMLElement,
  ): boolean;
  useFolderVisit(): WorkspaceFolderVisit | "expired" | null;
  useSettingsPaneTarget(): string | null;
  /** Whether Settings opened for the page it shows. */
  useSettingsPaneRequested(): boolean;
  useViewTarget(id: string): string | null;
  useSettingsSourceViewId(): string | null;
  /**
   * Capture before Settings hides the source. The returned callback prepares
   * the focus handoff for a normal close of that same visit.
   */
  registerSettingsFocusCapture(
    capture: (origin?: HTMLElement) => (() => void) | undefined,
  ): () => void;
  useExpandedToolIds(): Set<string>;
  useSetToolExpanded(): (id: string, expanded: boolean) => void;
  useSidebarDrawer(): WorkspaceDrawer;
  useSidebarWidth(): WorkspacePanelWidth;
  useDockWidth(): WorkspacePanelWidth;
  toggleSidebar(): void;
  closeCompactSidebar(): void;
  /** Brings the conversation into sight. The Dock stays beside it where it fits. */
  selectChat(): void;
  resumeChatFromMaterial(showDock: boolean): boolean;
  openView(id: string, options?: WorkspaceViewOpen): void;
  replaceViewTarget(id: string, target: string | null): void;
  /** Puts the caret into the field whenever the reader opens the view, until the call is undone. */
  focusWhenOpened(id: string, field: HTMLElement): () => void;
  /** Calls the listener with each target the view is shown with, the current one first. */
  subscribeViewTarget(id: string, listener: (target: string) => void): () => void;
  viewHref(id: string, target?: string): string;
  viewReference(id: string, target: string): string | undefined;
  taskViewReference(id: string, target: string, openedTarget: string): string | undefined;
  /** Shows a tab of the Dock. */
  selectDockView(id: string): void;
  /** Shows the view in the Dock for the reader to work in, so the caret goes to its field. */
  openDockView(id: string): void;
  /** Gives the Dock the conversation's room, or gives that room back. */
  fillWithDock(fill: boolean): void;
  closeDockView(id: string): void;
  closeOtherDockViews(id: string): void;
  closeAllDockViews(): void;
  pinFileView(id: string): void;
  reorderDockView(id: string, toIndex: number): DockTabPosition | null;
  collapseDock(): void;
  showDock(
    defaultViewId: string,
    presentation?: WorkspaceDockPresentation,
    origin?: HTMLElement,
  ): void;
  closeView(id: string): void;
  activeViewId(): string | null;
  dock(): WorkspaceDockSnapshot;
  /** Shows a page of Settings, with `null` the list of them, else the page it was left at. */
  openSettings(pane?: string | null, options?: Pick<WorkspaceViewOpen, "origin" | "target">): void;
  focusFile(path: string): void;
  openFile(path: string, line?: number, options?: WorkspaceFileOpen): WorkspaceFileIntent;
  updateFileViewer(
    intent: WorkspaceFileIntent,
    update: (viewer: WorkspaceFileViewer) => WorkspaceFileViewer,
    folderVisitId?: string,
  ): void;
  closeFile(viewId: string, folderVisitId?: string): void;
}
