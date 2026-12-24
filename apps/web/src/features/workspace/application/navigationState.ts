import { type FileQuote } from "@/features/workspace/public/fileReference";

export interface DockTabPosition {
  position: number;
  total: number;
}

export interface WorkspaceFileIntent {
  readonly path: string;
  readonly line: number;
  readonly expectedSha256?: string;
}

interface WorkspaceFileOpen {
  origin?: HTMLElement;
  restoreOrigin?: () => boolean;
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

export interface WorkspaceFileLineWindow {
  readonly startLine: number;
  readonly endLine: number;
  readonly fromEnd?: boolean;
}

interface WorkspaceFileScrollPosition {
  readonly version: FileQuote;
  readonly startLine: number;
  readonly endLine: number;
  readonly mode: WorkspaceFileMode;
  readonly top: number;
}

export interface WorkspaceFileViewer {
  readonly intent: WorkspaceFileIntent;
  readonly mode?: WorkspaceFileMode;
  readonly page?: WorkspaceFileLineWindow;
  // The active reader records scroll without publishing or persisting each event.
  readonly scroll: { current: WorkspaceFileScrollPosition | null };
}

export interface WorkspaceFileReader {
  readonly viewer: WorkspaceFileViewer;
  readonly pinned: boolean;
}

// Inspection history uses this instance until the tab closes.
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
  readonly dockReturn?: { readonly hiddenTab?: WorkspaceDockTab };
  readonly returnTarget: string | null;
  readonly returnLinkSource: string | null;
  readonly taskSource?: { readonly target: string; readonly href: string };
  readonly returnSubagentRunId: string | null;
  readonly returnFileViewer: WorkspaceFileViewer | null;
  readonly previous: WorkspaceInspection | null;
}

export type WorkspaceDockPresentation = "dock" | "when-narrow";

export type WorkspaceChatPresentation = "preserve-dock" | "hide-dock";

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

export interface WorkspacePanelLayout {
  layout: Readonly<Record<string, number>> | null;
  save(layout: Record<string, number>): void;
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
  useDock(): WorkspaceDockSnapshot;
  useInspection(): WorkspaceInspection | null;
  useMaterialLinkSource(): string | null;
  returnFromInspection(inspection: WorkspaceInspection): boolean;
  useFileFocus(): WorkspaceFileFocusSnapshot;
  useSubagentRunId(): string | null;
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
  useViewTarget(id: string): string | null;
  useSettingsSourceViewId(): string | null;
  // Capture before Settings hides the source. The returned callback prepares
  // the focus handoff for a normal close of that same visit.
  registerSettingsFocusCapture(
    capture: (origin?: HTMLElement) => (() => void) | undefined,
  ): () => void;
  useExpandedToolIds(): Set<string>;
  useSetToolExpanded(): (id: string, expanded: boolean) => void;
  useSidebarDrawer(): WorkspaceDrawer;
  useSidebarLayout(): WorkspacePanelLayout;
  useDockLayout(): WorkspacePanelLayout;
  toggleSidebar(): void;
  closeCompactSidebar(): void;
  selectChat(presentation?: WorkspaceChatPresentation): void;
  resumeChatFromMaterial(showDock: boolean): boolean;
  openView(id: string, options?: WorkspaceViewOpen): void;
  replaceViewTarget(id: string, target: string | null): void;
  // Calls the listener with each target the view is shown with, the current one first.
  subscribeViewTarget(id: string, listener: (target: string) => void): () => void;
  viewHref(id: string, target?: string): string;
  viewReference(id: string, target: string): string;
  taskViewReference(id: string, target: string, openedTarget: string): string | undefined;
  selectDockView(id: string): void;
  addDockView(id: string): void;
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
  setSettingsPane(pane: string | null): void;
  focusFile(path: string): void;
  openFile(path: string, line?: number, options?: WorkspaceFileOpen): WorkspaceFileIntent;
  updateFileViewer(
    intent: WorkspaceFileIntent,
    update: (viewer: WorkspaceFileViewer) => WorkspaceFileViewer,
    folderVisitId?: string,
  ): void;
  closeFile(viewId: string, folderVisitId?: string): void;
}
