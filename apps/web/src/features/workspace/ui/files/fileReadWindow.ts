import { useWorkspace } from "@/features/workspace/public/workspace";
import {
  useLayoutEffect,
  useRef,
  useState,
  type MouseEvent,
  type RefObject,
  type UIEvent,
} from "react";
import { useT, type Translate } from "@/lib/i18n/index";
import {
  isWorkspaceResolving,
  resolvedWorkspaceCwd,
  type ActiveSessionWorkspaceSelection,
} from "@/features/agent/public/session";
import {
  useCachedWorkspaceReadFile,
  useWorkspaceReadFile,
  type WorkspaceFileContent,
  type WorkspaceReadFileQuery,
} from "@/features/workspace/application/workspaceQueries";
import { openWorkspaceFile } from "@/features/workspace/public/navigation";
import {
  type WorkspaceFileIntent,
  type WorkspaceFileLineWindow,
  type WorkspaceFileMode,
  type WorkspaceFileViewer,
} from "@/features/workspace/application/navigationState";

const WINDOW_RADIUS = 200;

type LineWindow = Pick<WorkspaceReadFileQuery, "startLine" | "endLine" | "fromEnd">;

export type FileReadPaging = ReturnType<typeof useFileReadWindow>["paging"];

function initialWindow(line: number): LineWindow {
  return line > 0 ? { startLine: line, endLine: line + WINDOW_RADIUS } : {};
}

// What the accepted read shows and how many lines each adjacent page may add.
function shownLines(data: { startLine: number; endLine: number; totalLines: number } | undefined) {
  const first = data?.startLine ?? 1;
  const last = data?.endLine ?? 0;
  return {
    first,
    last,
    earlier: Math.min(WINDOW_RADIUS, first - 1),
    later: Math.min(WINDOW_RADIUS, Math.max(0, (data?.totalLines ?? 0) - last)),
  };
}

function coversWholeFile(file: { truncated?: boolean }, moreBefore: boolean, moreAfter: boolean) {
  return !file.truncated && !moreBefore && !moreAfter;
}

type DisplayedRead = { request: WorkspaceReadFileQuery; viewer: WorkspaceFileViewer };
type FileScrollPosition = { mode: WorkspaceFileMode; top: number };
type FileArrival = WorkspaceFileIntent | WorkspaceFileLineWindow;

// Which read the reader shows: the exact previous read while its replacement is
// pending, otherwise the accepted read for this request.
function retainedFileRead({
  read,
  accepted,
  previousRead,
  previousData,
  resolving,
}: {
  read: ReturnType<typeof useWorkspaceReadFile>;
  accepted: DisplayedRead | undefined;
  previousRead: DisplayedRead | undefined;
  previousData: ReturnType<typeof useCachedWorkspaceReadFile>;
  resolving: boolean;
}) {
  const retained = previousData !== undefined;
  const data = previousRead ? previousData : read.data;
  return {
    data,
    displayedRead: retained ? previousRead : accepted,
    retainedPending: retained && read.isFetching,
    loading: resolving || (data === undefined && (read.isPending || read.isPlaceholderData)),
  };
}

// Local navigation keeps the exact read it replaces on screen until the new read is accepted.
export function useFileReadWindow(
  workspace: ActiveSessionWorkspaceSelection,
  viewer: WorkspaceFileViewer,
  scrollPort: RefObject<HTMLDivElement | null>,
  onOpenFromStart: () => WorkspaceFileIntent,
  {
    visible,
    rendererAvailable,
    readingBody,
    sourceBody,
  }: {
    visible: boolean;
    rendererAvailable: boolean;
    readingBody: RefObject<HTMLDivElement | null>;
    sourceBody: RefObject<HTMLDivElement | null>;
  },
) {
  const workspaceAccess = useWorkspace();
  const { navigation } = workspaceAccess;
  const { intent } = viewer;
  const cwd = resolvedWorkspaceCwd(workspace);
  const [transitionFor, setTransitionFor] = useState<{
    intent: WorkspaceFileIntent;
    window?: WorkspaceFileLineWindow;
    previous: DisplayedRead;
  }>();
  const transition = transitionFor?.intent === intent ? transitionFor : undefined;
  const pendingPage = transition?.window;
  const page = pendingPage ?? viewer.page;
  const lineWindow = page ?? initialWindow(intent.line);
  const resolving = isWorkspaceResolving(workspace);
  const request = resolving ? undefined : { cwd, path: intent.path, ...lineWindow };
  const read = useWorkspaceReadFile(request);
  const acceptedData = read.isPlaceholderData ? undefined : read.data;
  const accepted = acceptedData &&
    request && {
      request,
      viewer: pendingPage ? { ...viewer, page: pendingPage } : viewer,
    };
  const previous = acceptedData === undefined ? transition?.previous : undefined;
  const previousRead = previous?.viewer.intent === intent ? { ...previous, viewer } : previous;
  // The exact origin is authoritative even if the query observer still has a placeholder.
  const previousData = useCachedWorkspaceReadFile(previousRead?.request);
  const { data, displayedRead, retainedPending, loading } = retainedFileRead({
    read,
    accepted,
    previousRead,
    previousData,
    resolving,
  });
  const displayedViewer = displayedRead?.viewer ?? viewer;
  const lines = shownLines(data);
  const moreBefore = lines.first > 1;
  const moreAfter = lines.later > 0;
  const unsupported = workspaceAccess.errors.isUnsupportedFile(read.error);
  const wholeFile = data !== undefined && coversWholeFile(data, moreBefore, moreAfter);
  const mode = displayedViewer.mode ?? (displayedViewer.intent.line > 0 ? "source" : "rendered");
  const canRender = wholeFile && !unsupported;
  const modeSwitch = canRender && rendererAvailable;
  const showRendered = modeSwitch && mode === "rendered";

  useLayoutEffect(() => {
    if (!transition || !visible || !acceptedData) return;
    // An inspection captures the last accepted page, even if a replacement is in flight.
    if (pendingPage) navigation.updateFileViewer(intent, { page: pendingPage });
    setTransitionFor((current) => (current === transition ? undefined : current));
  }, [acceptedData, intent, navigation, pendingPage, transition, visible]);

  const arrival = page ?? intent;
  const scrollMode = showRendered ? "rendered" : "source";
  const scrollData =
    !unsupported && (page || (intent.line <= 0 && wholeFile)) ? acceptedData : undefined;
  const positions = useRef(
    new WeakMap<WorkspaceFileContent, WeakMap<FileArrival, FileScrollPosition>>(),
  );
  const arrived = useRef<FileArrival>(null);
  useLayoutEffect(() => {
    const host = scrollPort.current;
    if (!visible || !host) return;
    if (acceptedData === undefined) {
      if (previousData === undefined && arrived.current !== arrival) arrived.current = null;
      return;
    }
    if (arrived.current === arrival) return;
    // FileView places positive line targets.
    if (page || intent.line <= 0) {
      const position = scrollData && positions.current.get(scrollData)?.get(arrival);
      host.scrollTop = 0;
      if (position?.mode === scrollMode && position.top > 0) {
        const body = readingBody.current;
        if (!body) return;
        // The accepted bytes can precede the renderer's actual scrollable layout.
        const observer = new ResizeObserver(() => {
          if (scrollMode === "rendered" && sourceBody.current) return;
          if (host.scrollHeight <= host.clientHeight) return;
          observer.disconnect();
          arrived.current = arrival;
          if (host.scrollTop === 0) host.scrollTop = position.top;
        });
        observer.observe(body);
        return () => observer.disconnect();
      }
    }
    arrived.current = arrival;
  }, [
    acceptedData,
    arrival,
    page,
    scrollPort,
    intent,
    previousData,
    scrollData,
    scrollMode,
    visible,
    readingBody,
    sourceBody,
  ]);

  const onScroll = ({ currentTarget, target }: UIEvent<HTMLDivElement>) => {
    if (!visible || target !== currentTarget || !scrollData || arrived.current !== arrival) return;
    let positionsForRead = positions.current.get(scrollData);
    if (!positionsForRead) {
      positionsForRead = new WeakMap();
      positions.current.set(scrollData, positionsForRead);
    }
    positionsForRead.set(arrival, { mode: scrollMode, top: currentTarget.scrollTop });
  };

  const loadPage = (control: HTMLElement, window: WorkspaceFileLineWindow) => {
    if (!displayedRead) return;
    if (control.ownerDocument.activeElement === control) {
      scrollPort.current?.focus({ preventScroll: true });
    }
    setTransitionFor({ intent, window, previous: displayedRead });
  };
  const retainReadFor = (nextIntent: WorkspaceFileIntent) => {
    setTransitionFor(displayedRead ? { intent: nextIntent, previous: displayedRead } : undefined);
  };

  const pagePending = page !== undefined && retainedPending;
  return {
    cwd,
    read,
    page,
    data,
    loading,
    shown: acceptedData !== undefined || previousData !== undefined,
    unsupported,
    wholeFile,
    mode,
    canRender,
    modeSwitch,
    showRendered,
    onScroll,
    retainedPrevious: previousData !== undefined,
    awaitingPrevious: previousRead !== undefined,
    displayedRead,
    displayedViewer,
    setDisplayedMode: (mode: WorkspaceFileMode) => {
      if (displayedViewer.intent === intent) {
        navigation.updateFileViewer(intent, { mode });
        return;
      }
      setTransitionFor((current) => {
        const previous = current?.previous;
        if (current?.intent !== intent || previous?.viewer.intent !== displayedViewer.intent) {
          return current;
        }
        return { ...current, previous: { ...previous, viewer: { ...previous.viewer, mode } } };
      });
    },
    retainedPending,
    pagePending,
    moreBefore,
    moreAfter,
    paging: {
      earlier: lines.earlier,
      later: lines.later,
      pending: pagePending,
      unavailable: read.isPlaceholderData || retainedPending,
      fromEnd: Boolean(lineWindow.fromEnd),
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
    goToLine: (line: number) =>
      retainReadFor(openWorkspaceFile(workspaceAccess, intent.path, line)),
    openFromStart: () => retainReadFor(onOpenFromStart()),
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
  placeholderFetching: boolean;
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
  const pending = jump && (read.awaitingPrevious ? read.retainedPending : read.placeholderFetching);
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
  return {
    title: t("file.error.requestedRange", {
      start: read.page.startLine,
      end: read.page.endLine,
    }),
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

// A whole file's length is already in its gutter; only a partial read needs its range named.
export function fileRangeSummary(
  t: ReturnType<typeof useT>,
  data: { startLine: number; endLine: number; totalLines: number },
): string {
  return t("file.range", { start: data.startLine, end: data.endLine, total: data.totalLines });
}
