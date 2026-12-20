import { useWorkspace } from "@/features/workspace/public/workspace";
import { useRuntimeGeneration } from "@/features/connection/public/runtime";
import {
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
  type MouseEvent,
  type RefObject,
  type UIEvent,
} from "react";
import { type Translate } from "@/lib/i18n/index";
import {
  isWorkspaceResolving,
  resolvedWorkspaceCwd,
  resolvedWorkspaceId,
  type ActiveSessionWorkspaceSelection,
} from "@/features/agent/public/session";
import {
  useCachedWorkspaceReadFile,
  useWorkspaceReadFile,
  type WorkspaceReadFileQuery,
} from "@/features/workspace/application/workspaceQueries";
import {
  type WorkspaceFileIntent,
  type WorkspaceFileLineWindow,
  type WorkspaceFileMode,
  type WorkspaceFileViewer,
} from "@/features/workspace/application/navigationState";

const WINDOW_RADIUS = 200;

export type FileReadPaging = ReturnType<typeof useFileReadWindow>["paging"];

function fileReadRequest(
  workspaceId: string,
  cwd: string | undefined,
  viewer: WorkspaceFileViewer,
): WorkspaceReadFileQuery {
  const { path, line } = viewer.intent;
  const window =
    viewer.page ?? (line > 0 ? { startLine: line, endLine: line + WINDOW_RADIUS } : undefined);
  return { workspaceId, cwd, path, startLine: window?.startLine, endLine: window?.endLine };
}

// What the accepted read shows and how many lines each adjacent page may add.
function shownLines(data: { startLine: number; endLine: number; moreAfter: boolean } | undefined) {
  const first = data?.startLine ?? 1;
  const last = data?.endLine ?? 0;
  return {
    first,
    last,
    earlier: Math.min(WINDOW_RADIUS, first - 1),
    later: data?.moreAfter ? WINDOW_RADIUS : 0,
  };
}

function coversWholeFile(file: { truncated?: boolean }, moreBefore: boolean, moreAfter: boolean) {
  return !file.truncated && !moreBefore && !moreAfter;
}

type FileScroll = WorkspaceFileViewer["scroll"];
type FileReadChange = Pick<WorkspaceFileViewer, "scroll"> &
  (Pick<WorkspaceFileViewer, "intent"> | { readonly page: WorkspaceFileLineWindow });

function applyReadChange(viewer: WorkspaceFileViewer, change: FileReadChange): WorkspaceFileViewer {
  return "intent" in change ? change : { ...viewer, ...change };
}

// Local navigation keeps the exact read it replaces on screen until the new read is accepted.
export function useFileReadWindow(
  workspace: ActiveSessionWorkspaceSelection,
  viewer: WorkspaceFileViewer,
  scrollPort: RefObject<HTMLDivElement | null>,
  {
    visible,
    folderVisitId,
    rendererAvailable,
    readingBody,
    sourceBody,
  }: {
    visible: boolean;
    folderVisitId?: string;
    rendererAvailable: boolean;
    readingBody: RefObject<HTMLDivElement | null>;
    sourceBody: RefObject<HTMLDivElement | null>;
  },
) {
  const { navigation, errors } = useWorkspace();
  const connection = useRuntimeGeneration();
  const { intent } = viewer;
  const cwd = resolvedWorkspaceCwd(workspace);
  const workspaceId = resolvedWorkspaceId(workspace);
  const [transitionFor, setTransitionFor] = useState<{
    intent: WorkspaceFileIntent;
    change: FileReadChange;
  }>();
  const transition = transitionFor?.intent === intent ? transitionFor : undefined;
  const requestedViewer = transition ? applyReadChange(viewer, transition.change) : viewer;
  const { page, intent: requestedIntent } = requestedViewer;
  const resolving = isWorkspaceResolving(workspace);
  const request = workspaceId ? fileReadRequest(workspaceId, cwd, requestedViewer) : undefined;
  const read = useWorkspaceReadFile(request);
  const acceptedRead = read.isPlaceholderData ? undefined : read.data;
  const requestPending = request !== undefined && acceptedRead === undefined && read.isFetching;
  // Use the current viewer's exact read while its proposed replacement is unavailable.
  const previousRequest =
    transition && acceptedRead === undefined && workspaceId
      ? fileReadRequest(workspaceId, cwd, viewer)
      : undefined;
  const previousRead = useCachedWorkspaceReadFile(previousRequest);
  const displayedRead = previousRequest ? previousRead : read.data;
  const data = displayedRead?.file;
  const retainedPrevious = previousRead !== undefined;
  const retainedPending = retainedPrevious && requestPending;
  const loading =
    resolving ||
    (request !== undefined && data === undefined && (read.isPending || read.isPlaceholderData));
  const shown = acceptedRead !== undefined || retainedPrevious;
  const displayedViewer = retainedPrevious ? viewer : requestedViewer;
  const lines = shownLines(data);
  const moreBefore = lines.first > 1;
  const moreAfter = lines.later > 0;
  const unsupported = errors.isUnsupportedFile(read.error);
  const wholeFile = data !== undefined && coversWholeFile(data, moreBefore, moreAfter);
  const mode = displayedViewer.mode ?? (displayedViewer.intent.line > 0 ? "source" : "rendered");
  const canRender = wholeFile && !unsupported;
  const modeSwitch = canRender && rendererAvailable;
  const showRendered = modeSwitch && mode === "rendered";

  useLayoutEffect(() => {
    if (!transitionFor || (transition && (!visible || acceptedRead === undefined))) return;
    if (transition) {
      navigation.updateFileViewer(
        intent,
        (current) => applyReadChange(current, transition.change),
        folderVisitId,
      );
    }
    setTransitionFor((current) => (current === transitionFor ? undefined : current));
  }, [acceptedRead, folderVisitId, intent, navigation, transition, transitionFor, visible]);

  const { scroll } = displayedViewer;
  const placeLine = displayedViewer.page === undefined && displayedViewer.intent.line > 0;
  const placeAtEnd = displayedViewer.page?.fromEnd === true;
  const scrollMode = showRendered ? "rendered" : "source";
  const scrollData = shown && !unsupported ? data : undefined;
  const cached =
    displayedRead !== undefined && (connection === null || displayedRead.connection !== connection);
  const arrived = useRef<FileScroll>(null);
  const [resetScroll, setResetScroll] = useState<FileScroll>();
  const savedPosition = useCallback(() => {
    const position = scroll.current;
    return position &&
      scrollData &&
      position.mode === scrollMode &&
      position.version.path === scrollData.version.path &&
      position.version.sha256 === scrollData.version.sha256 &&
      position.startLine === scrollData.startLine &&
      position.endLine === scrollData.endLine
      ? position
      : undefined;
  }, [scroll, scrollData, scrollMode]);
  const shouldCenterTarget = useCallback(() => savedPosition() === undefined, [savedPosition]);
  useLayoutEffect(() => {
    const host = scrollPort.current;
    if (!visible || !host) return;
    if (!shown) {
      arrived.current = null;
      return;
    }
    if (arrived.current === scroll) return;
    // The cached response can precede validation of the file on return.
    if (scroll.current && read.isFetching && !retainedPrevious) return;
    const position = savedPosition();
    const previousVersion = scroll.current?.version;
    if (
      previousVersion &&
      scrollData &&
      !cached &&
      read.error == null &&
      previousVersion.path === scrollData.version.path &&
      previousVersion.sha256 !== scrollData.version.sha256
    ) {
      scroll.current = null;
      setResetScroll(scroll);
      host.scrollTop = 0;
    }
    const initialTop = position?.top ?? (placeAtEnd ? "end" : 0);
    // FileView places fresh positive line targets.
    if (!placeLine || position) host.scrollTop = 0;
    if (initialTop === "end" || initialTop > 0) {
      const body = readingBody.current;
      if (!body) return;
      // The accepted bytes can precede the renderer's actual scrollable layout.
      const observer = new ResizeObserver(() => {
        if (scrollMode === "rendered" && sourceBody.current) return;
        if (host.scrollHeight <= host.clientHeight) return;
        observer.disconnect();
        arrived.current = scroll;
        if (host.scrollTop === 0)
          host.scrollTop = initialTop === "end" ? host.scrollHeight : initialTop;
      });
      observer.observe(body);
      return () => observer.disconnect();
    }
    arrived.current = scroll;
  }, [
    cached,
    placeLine,
    placeAtEnd,
    read.error,
    read.isFetching,
    retainedPrevious,
    scroll,
    scrollData,
    scrollPort,
    shown,
    savedPosition,
    scrollMode,
    visible,
    readingBody,
    sourceBody,
  ]);

  const onScroll = ({ currentTarget, target }: UIEvent<HTMLDivElement>) => {
    if (!visible || target !== currentTarget || !scrollData || arrived.current !== scroll) return;
    scroll.current = {
      version: scrollData.version,
      startLine: scrollData.startLine,
      endLine: scrollData.endLine,
      mode: scrollMode,
      top: Math.max(0, currentTarget.scrollTop),
    };
  };

  const loadPage = (control: HTMLElement, window: WorkspaceFileLineWindow) => {
    if (!shown) return;
    if (control.ownerDocument.activeElement === control) {
      scrollPort.current?.focus({ preventScroll: true });
    }
    setTransitionFor({ intent, change: { page: window, scroll: { current: null } } });
  };
  const goToLine = (line: number) => {
    setTransitionFor({
      intent,
      change: { intent: { ...intent, line }, scroll: { current: null } },
    });
  };

  const pagePending = page !== undefined && retainedPending;
  return {
    cwd,
    read,
    page,
    targetLine: requestedIntent.line,
    data,
    cached,
    positionReset: resetScroll === scroll,
    loading,
    shown,
    unsupported,
    wholeFile,
    mode,
    canRender,
    modeSwitch,
    showRendered,
    shouldCenterTarget,
    onScroll,
    retainedPrevious,
    awaitingPrevious: previousRequest !== undefined,
    displayedViewer,
    setDisplayedMode: (mode: WorkspaceFileMode) =>
      navigation.updateFileViewer(
        intent,
        (current) => (current.mode === mode ? current : { ...current, mode }),
        folderVisitId,
      ),
    requestPending,
    retainedPending,
    pagePending,
    moreBefore,
    moreAfter,
    paging: {
      earlier: lines.earlier,
      later: lines.later,
      pending: pagePending,
      unavailable: read.isPlaceholderData || retainedPending,
      fromEnd: Boolean(page?.fromEnd),
      loadEarlier: (event: MouseEvent<HTMLElement>) =>
        loadPage(event.currentTarget, {
          startLine: Math.max(1, lines.first - WINDOW_RADIUS),
          endLine: lines.first - 1,
          fromEnd: true,
        }),
      loadLater: (event: MouseEvent<HTMLElement>) =>
        loadPage(event.currentTarget, {
          startLine: lines.last + 1,
          endLine: lines.last + lines.later,
        }),
    },
    goToLine,
    openFromStart: () => goToLine(0),
  };
}

interface FileReadFacts {
  page: WorkspaceFileLineWindow | undefined;
  targetLine: number;
  error: unknown;
  invalidRequest: boolean;
  retained: boolean;
  retainedPrevious: boolean;
  awaitingPrevious: boolean;
  retainedPending: boolean;
  requestPending: boolean;
}

// A line jump either waits, is rejected while the previous read stays, or fails.
function describeJump(t: Translate, read: FileReadFacts) {
  const jump = !read.page && read.targetLine > 0;
  const invalidLine = jump && read.invalidRequest;
  const rejectedJump = invalidLine && read.retainedPrevious;
  const failureTitle =
    jump && read.retainedPrevious && read.error != null
      ? t("file.error.requestedLine", { line: read.targetLine })
      : undefined;
  const pending = jump && read.requestPending;
  const pendingLabel = pending ? t("file.goToLine.pending", { line: read.targetLine }) : undefined;
  return {
    rejectedJump,
    rejectedInitialLine: invalidLine && !read.retained,
    jumpFailureTitle: failureTitle,
    jumpLabel: rejectedJump ? failureTitle : pendingLabel,
  };
}

function pageFailure(t: Translate, read: FileReadFacts) {
  if (!read.page || !read.awaitingPrevious || read.error == null) return undefined;
  const { startLine, endLine } = read.page;
  return {
    title:
      startLine === endLine
        ? t("file.error.requestedRange.single", { line: startLine })
        : t("file.error.requestedRange", { start: startLine, end: endLine }),
    sub: "",
    size: "compact" as const,
  };
}

export function describeFileRead(t: Translate, read: FileReadFacts) {
  const jump = describeJump(t, read);
  const pageError = pageFailure(t, read);
  return {
    ...jump,
    refreshFailed:
      read.retained && read.error != null && !read.retainedPending && !jump.rejectedJump,
    pageError,
    readError: pageError ?? openingError(t, jump.rejectedInitialLine, read.targetLine),
  };
}

// The reader's own failure when no page failed: a rejected opening line or the file.
function openingError(t: Translate, rejectedLine: boolean, line: number) {
  return rejectedLine
    ? {
        title: t("file.error.requestedLine", { line }),
        sub: "",
        retryLabel: t("file.openFromStart"),
      }
    : { title: t("file.error.title"), sub: t("file.error.sub") };
}
