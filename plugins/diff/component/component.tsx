import { summarizeWorkingTreeChanges } from "./workingTreeChanges";
import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { isErrorType } from "@flame/runtime-client";
import { Copy, FileDiff } from "@flame/icons/react";
import {
  defineComponent,
  type WorkspaceComponentProps,
  type WorkspaceComponentContext,
  type WorkspaceChangesActionInput,
  failureText,
  useTranslator,
} from "@flame/component-sdk";
import {
  Checkbox,
  type DiffLineRange,
  DiffStat,
  isImeKey,
  Metadata,
  Panel,
  PanelHeader,
  RecordButton,
  RecordSummary,
  SearchField,
  useContentVisible,
  useCopy,
  Label,
  Button,
  Tooltip,
  Icon,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
import {
  type Read,
  type Selection,
  diffWorkspace,
  fileNavigation,
  presentDiff,
  reviewProgress,
  useDiffRead,
  worktreeReviewProgress,
} from "./diffRead";
import type { Query } from "./visualDiff";
import { type PendingFocus, useDiffFocusRestoration } from "./diffFocus";
import {
  DiffDetails,
  DiffFileReader,
  DiffOverview,
  DiffManifestNotices,
  DiffReadFeedback,
  DiffReaderNavigation,
  DiffReaderToolbar,
  type DiffLayout,
  DiffScopeToolbar,
} from "./diffViews";
import { DiffReview, hasReviewInput, type ReviewDraft } from "./DiffReview";
import { reviewSource } from "./reviewFeedback";
import {
  captureViewedFiles,
  viewedFilesScope,
  type ViewedFileStore,
} from "./viewedFiles";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

type Workspace = ReturnType<typeof diffWorkspace>;

interface DiffPosition {
  version: string;
  patch: string | undefined;
  filePath: string | undefined;
  top: number;
}

interface DiffBookmark {
  focusRevision: bigint;
  focusPath: string;
  query: Query;
  filter: string;
  onlyPending: boolean;
  layout: DiffLayout;
  selection: Selection;
  overviewTop: number;
  position: DiffPosition | undefined;
}

export const WorkspaceDiff = defineComponent<
  unknown,
  unknown,
  WorkspaceComponentContext<"changes">
>((source) => {
  const bookmarks = new Map<string, DiffBookmark>();
  const reviews = new Map<string, ReviewDraft>();
  const viewedFiles = captureViewedFiles(source);
  source.signal.addEventListener(
    "abort",
    () => {
      bookmarks.clear();
      reviews.clear();
    },
    { once: true },
  );

  return function WorkspaceDiffView({ context, locale }) {
    const workspace = useMemo(
      () => diffWorkspace(context.workspace),
      [context.workspace],
    );
    const scope = viewedFilesScope(context.sessionId, workspace.workspaceId);
    return (
      <DiffPane
        key={JSON.stringify([
          scope,
          workspace.focusRevision.toString(),
          workspace.focusPath,
        ])}
        context={context}
        locale={locale}
        workspace={workspace}
        bookmarks={bookmarks}
        reviews={reviews}
        viewedFiles={viewedFiles}
        scope={scope}
        sourceSignal={source.signal}
      />
    );
  };
});

function DiffPane({
  context,
  locale,
  workspace,
  bookmarks,
  reviews,
  viewedFiles,
  scope,
  sourceSignal,
}: WorkspaceComponentProps<"changes"> & {
  workspace: Workspace;
  bookmarks: Map<string, DiffBookmark>;
  reviews: Map<string, ReviewDraft>;
  viewedFiles: ViewedFileStore;
  scope: string;
  sourceSignal: AbortSignal;
}) {
  const t = useTranslator(CATALOGS, locale);
  const visible = useContentVisible();
  const { runtime, signal: componentSignal, track } = context;
  const [bookmark] = useState(() => {
    const previous = bookmarks.get(scope);
    return previous?.focusRevision === workspace.focusRevision &&
      previous.focusPath === workspace.focusPath
      ? previous
      : undefined;
  });
  const [query, setQuery] = useState<Query>(
    () =>
      bookmark?.query ?? {
        mode: "all",
        ...(workspace.focusPath ? { path: workspace.focusPath } : {}),
      },
  );
  const timeFormat = useMemo(
    () => new Intl.DateTimeFormat(locale, { timeStyle: "medium" }),
    [locale],
  );
  const [filter, setFilter] = useState(bookmark?.filter ?? "");
  const [onlyPending, setOnlyPending] = useState(
    bookmark?.onlyPending ?? false,
  );
  const [layout, setLayout] = useState<DiffLayout>(
    bookmark?.layout ?? "unified",
  );
  const [reviewDraft, setReviewDraft] = useState<ReviewDraft>(
    () => reviews.get(scope) ?? { notes: [] },
  );
  const viewed = useSyncExternalStore(viewedFiles.subscribe, () =>
    viewedFiles.read(scope),
  );
  const [selection, setSelection] = useState<Selection>(
    () =>
      bookmark?.selection ??
      (workspace.focusPath
        ? { view: "file", path: workspace.focusPath, returnTo: "source" }
        : { view: "files", path: null }),
  );
  const [changedReader, setChangedReader] = useState<string>();

  const bodyViewport = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const refreshButton = useRef<HTMLButtonElement>(null);
  const overviewScroll = useRef(bookmark?.overviewTop ?? 0);
  const position = useRef(bookmark?.position);
  const positionedRead = useRef<Read["accepted"]>(undefined);
  const lastFocus = useRef<HTMLElement>(null);
  const pendingFocus = useRef<PendingFocus | null>(null);
  const reviewLine = useRef<(lines: DiffLineRange) => void>(null);
  const openReview = useCallback(
    (lines: DiffLineRange) => reviewLine.current?.(lines),
    [],
  );

  const {
    read,
    refresh: readDiff,
    observationFailed,
  } = useDiffRead({
    runtime,
    signal: componentSignal,
    track,
    workspace,
    query,
    visible,
    onAccepted: (manifest) =>
      setSelection((current) =>
        current.view === "file" &&
        !manifest.some((file) => file.path === current.path)
          ? { path: current.path, view: "files" }
          : current,
      ),
    onFailed: () => {
      pendingFocus.current = null;
    },
  });

  const refresh = useCallback(async () => {
    if (
      (await readDiff()) &&
      query.mode === "all" &&
      !componentSignal.aborted
    ) {
      context.workspaceFiles?.refreshChanges();
    }
  }, [readDiff, query.mode, componentSignal, context.workspaceFiles]);

  const {
    accepted,
    files,
    hasFiles,
    selected,
    file,
    readableRendering,
    filePatch,
    returnsToFiles,
    readingOverview,
    scoped,
    refreshFailed,
  } = presentDiff(read, selection, query);
  const readFailure = read.error && {
    title: t(`status.error.${query.mode}`),
    detail: isErrorType(read.error.cause, "vcs_unavailable")
      ? t("read.gitRequired")
      : failureText(read.error.cause, t("read.failed")),
  };
  const retainedFailure = refreshFailed ? readFailure : undefined;
  const missingFile =
    accepted && !selected && selection.path
      ? {
          path: selection.path,
          outcome: t("file.unchanged"),
        }
      : undefined;
  const overviewOutcome = hasFiles ? missingFile?.outcome : undefined;
  const filePath = file?.path;
  const fileChanges = file ? t("file.changes", { path: file.path }) : undefined;
  const showingReader = file !== undefined;
  const patch = (showingReader ? filePatch : accepted?.clipboardPatch) ?? "";
  const copyLabel = t(
    showingReader
      ? "patch.copyFile"
      : accepted?.clipboardPartial || accepted?.query.path !== undefined
        ? "patch.copyIncluded"
        : "patch.copyAll",
  );
  const copyPatch = useCopy(patch, copyLabel);
  const copyAction = patch ? (
    <Tooltip>
      <Button
        aria-label={copyLabel}
        onClick={() => void copyPatch()}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={Copy} size="sm" />
      </Button>
      <Tooltip.Content>{copyLabel}</Tooltip.Content>
    </Tooltip>
  ) : null;
  const currentRead = !read.loading && !read.error && accepted?.query === query;
  const viewedInMode = accepted && viewed?.[accepted.query.mode];
  const progress = useMemo(
    () =>
      context.sessionId && accepted
        ? reviewProgress(accepted, viewedInMode)
        : undefined,
    [accepted, context.sessionId, viewedInMode],
  );
  const fileState = file && progress?.states.get(file.path);
  const viewedAction =
    accepted && file && fileState && filePatch ? (
      <Checkbox
        checked={fileState === "viewed"}
        onCheckedChange={(checked) => {
          if (sourceSignal.aborted || componentSignal.aborted) return;
          viewedFiles.update(
            scope,
            accepted.query.mode,
            file.path,
            checked
              ? { comparison: accepted.comparison, patch: filePatch }
              : undefined,
          );
        }}
      >
        <Checkbox.Content>
          <Checkbox.Control>
            <Checkbox.Indicator />
          </Checkbox.Control>
          <Label>{t("review.viewed")}</Label>
        </Checkbox.Content>
      </Checkbox>
    ) : null;
  const canReview = Boolean(context.sessionId && context.composer);
  const review = canReview ? reviewSource(accepted, file) : undefined;
  const reviewAction =
    canReview &&
    (review || reviewDraft.editor || reviewDraft.notes.length > 0) ? (
      <DiffReview
        ref={reviewLine}
        context={context}
        t={t}
        workspace={workspace}
        source={review}
        draft={reviewDraft}
        onDraft={(next) => {
          if (sourceSignal.aborted || componentSignal.aborted) return;
          const editor = hasReviewInput(next.editor) ? next.editor : undefined;
          if (editor || next.notes.length > 0) {
            reviews.set(scope, { notes: next.notes, editor });
          } else {
            reviews.delete(scope);
          }
          setReviewDraft(next);
        }}
        onRetire={() => {
          (refreshButton.current ?? heading.current)?.focus();
        }}
      />
    ) : null;
  const acceptedStatus = accepted
    ? t(
        currentRead
          ? `comparison.${accepted.query.mode}`
          : `status.stale.${accepted.query.mode}`,
      )
    : undefined;
  const showAcceptedScope =
    !showingReader &&
    accepted !== undefined &&
    accepted.query.mode !== query.mode;
  const pendingReview =
    onlyPending && progress?.states.size ? progress.states : undefined;
  const { matching, navigationFiles, index } = fileNavigation(
    files,
    filter,
    file?.path,
    pendingReview,
  );
  const positionVersion =
    accepted &&
    JSON.stringify([
      accepted.comparison,
      accepted.query,
      file ?? [filter, matching],
    ]);
  const positionPatch = file && accepted?.rendered.get(file.path)?.source;
  const bodyScrollKey = useMemo(
    () => (positionVersion ? { positionVersion, positionPatch } : undefined),
    [positionVersion, positionPatch],
  );

  function filterFiles(next: string) {
    if (next === filter) return;
    setFilter(next);
    if (bodyViewport.current) bodyViewport.current.scrollTop = 0;
  }
  function openFile(path: string, navigation?: HTMLButtonElement) {
    if (!file) overviewScroll.current = bodyViewport.current?.scrollTop ?? 0;
    const active = document.activeElement;
    pendingFocus.current =
      navigation && navigation === active && !navigation.disabled
        ? { target: "navigation", active: navigation }
        : { target: "file", active };
    setSelection({
      path,
      view: "file",
      returnTo: selection.view === "file" ? selection.returnTo : "files",
    });
  }
  function showFiles() {
    const workspaceQuery =
      !returnsToFiles &&
      (query.path !== undefined || accepted?.query.path !== undefined)
        ? { mode: query.mode }
        : undefined;
    pendingFocus.current = {
      target: "list",
      active: document.activeElement,
      query: workspaceQuery,
    };
    setSelection((current) => ({ path: current.path, view: "files" }));
    if (workspaceQuery) setQuery(workspaceQuery);
  }
  useLayoutEffect(() => {
    setChangedReader(undefined);
    if (filePath !== undefined && bodyViewport.current) {
      bodyViewport.current.scrollTop = 0;
    }
  }, [filePath]);
  useDiffFocusRestoration(
    {
      pending: pendingFocus,
      last: lastFocus,
      refreshButton,
      search,
      heading,
      list,
      bodyViewport,
      overviewScroll,
    },
    { file, showingReader, accepted, hasFiles, selection, error: read.error },
  );
  useLayoutEffect(() => {
    const body = bodyViewport.current;
    if (
      visible &&
      body?.clientHeight &&
      accepted &&
      positionVersion !== undefined
    ) {
      const previous = position.current;
      if (previous && positionedRead.current !== accepted) {
        if (
          previous.version === positionVersion &&
          previous.patch === positionPatch
        ) {
          body.scrollTop = previous.top;
        } else if (filePath !== undefined && previous.filePath === filePath) {
          body.scrollTop = 0;
          setChangedReader(filePath);
        }
      }
      positionedRead.current = accepted;
      position.current = {
        version: positionVersion,
        patch: positionPatch,
        filePath,
        top: body.scrollTop,
      };
    }
    if (!sourceSignal.aborted) {
      bookmarks.set(scope, {
        focusRevision: workspace.focusRevision,
        focusPath: workspace.focusPath,
        query,
        filter,
        onlyPending,
        layout,
        selection,
        overviewTop: overviewScroll.current,
        position: position.current,
      });
    }
  });

  return (
    <Panel
      bodyViewportRef={bodyViewport}
      bodyScrollKey={bodyScrollKey}
      label={t("panel.title")}
      style={showingReader ? { maxWidth: "none" } : undefined}
      onFocusCapture={(event) => {
        lastFocus.current = event.target;
      }}
      onScrollCapture={(event) => {
        const body = bodyViewport.current;
        if (
          visible &&
          event.target === body &&
          body?.clientHeight &&
          position.current
        )
          position.current.top = body.scrollTop;
      }}
      onKeyDown={(event) => {
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          !showingReader ||
          !returnsToFiles
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        showFiles();
      }}
      header={<PanelHeader size="md" title={t("panel.title")} />}
      controls={
        <>
          {!showingReader && (
            <DiffScopeToolbar
              t={t}
              scoped={scoped}
              mode={query.mode}
              readingOverview={readingOverview}
              loading={read.loading}
              failure={retainedFailure}
              refreshRef={refreshButton}
              filter={
                hasFiles && (
                  <SearchField value={filter} onClear={() => filterFiles("")}>
                    <SearchField.Group>
                      <SearchField.SearchIcon />
                      <SearchField.Input
                        ref={search}
                        aria-label={t("filter.label")}
                        placeholder={t("filter.placeholder")}
                        onChange={(event) => filterFiles(event.target.value)}
                      />
                      <SearchField.ClearButton aria-label={t("filter.clear")} />
                    </SearchField.Group>
                  </SearchField>
                )
              }
              reviewAction={reviewAction}
              onShowFiles={showFiles}
              onMode={(mode) =>
                setQuery((current) =>
                  current.mode === mode ? current : { ...current, mode },
                )
              }
              onRefresh={() => void refresh()}
            />
          )}
          <Metadata
            role="status"
            aria-atomic="true"
            className={showAcceptedScope ? undefined : "sr-only"}
          >
            {acceptedStatus}
          </Metadata>
          {showingReader ? (
            <DiffReaderToolbar
              t={t}
              file={file}
              heading={heading}
              navigation={
                file && (
                  <DiffReaderNavigation
                    t={t}
                    files={navigationFiles}
                    index={index}
                    filtered={
                      Boolean(filter || pendingReview) &&
                      navigationFiles === matching
                    }
                    changes={fileChanges}
                    onOpen={openFile}
                  />
                )
              }
              failure={retainedFailure}
              loading={read.loading}
              readable={readableRendering !== undefined}
              layout={layout}
              onLayout={setLayout}
              viewedAction={viewedAction}
              copyAction={copyAction}
              reviewAction={reviewAction}
              returnsToFiles={returnsToFiles}
              onShowFiles={showFiles}
              onRefresh={() => void refresh()}
            />
          ) : null}
          <Metadata
            role="status"
            aria-atomic="true"
            className={overviewOutcome ? undefined : "sr-only"}
          >
            {overviewOutcome}
          </Metadata>
        </>
      }
    >
      <DiffReadFeedback
        t={t}
        mode={query.mode}
        loading={read.loading && !accepted}
        failure={readFailure}
      />
      {observationFailed && (
        <Metadata role="status">{t("read.manualRefresh")}</Metadata>
      )}
      {accepted && (
        <>
          <DiffManifestNotices
            t={t}
            hasFiles={hasFiles}
            missingFile={missingFile}
          />
          <DiffDetails
            t={t}
            accepted={accepted}
            acceptedStatus={file ? acceptedStatus : undefined}
            file={file}
            root={workspace.hostPath}
            timeFormat={timeFormat}
            terminal={
              context.workspaceFiles?.openTerminal
                ? { open: context.workspaceFiles.openTerminal, refresh }
                : undefined
            }
          />
          {filePath !== undefined && changedReader === filePath ? (
            <Metadata role="status">{t("reader.updated")}</Metadata>
          ) : fileState === "changed" ? (
            <Metadata role="status">{t("review.updated")}</Metadata>
          ) : null}
          {hasFiles && (
            <div hidden={showingReader}>
              <DiffOverview
                t={t}
                files={files}
                matching={matching}
                filtered={Boolean(filter)}
                currentPath={selection.path}
                listRef={list}
                progress={progress}
                onlyPending={Boolean(pendingReview)}
                onOnlyPendingChange={(value) => {
                  setOnlyPending(value);
                  if (bodyViewport.current) bodyViewport.current.scrollTop = 0;
                }}
                copyAction={showingReader ? null : copyAction}
                onSelect={(path) => openFile(path)}
              />
            </div>
          )}
          {file && (
            <DiffFileReader
              t={t}
              file={file}
              rendered={readableRendering}
              layout={layout}
              label={fileChanges}
              onReviewLines={review ? openReview : undefined}
            />
          )}
        </>
      )}
    </Panel>
  );
}

export const WorktreeChanges = defineComponent<
  unknown,
  unknown,
  WorkspaceComponentContext<"changes">
>((source) => {
  const viewedFiles = captureViewedFiles(source);
  return (props) => (
    <WorktreeChangesRow
      {...props}
      input={props.input as WorkspaceChangesActionInput | undefined}
      viewedFiles={viewedFiles}
    />
  );
});

function WorktreeChangesRow({
  context,
  locale,
  input,
  viewedFiles,
}: WorkspaceComponentProps<"changes", WorkspaceChangesActionInput> & {
  viewedFiles: ViewedFileStore;
}) {
  const t = useTranslator(CATALOGS, locale);
  const visible = useContentVisible();
  const summary = summarizeWorkingTreeChanges(input?.changes);
  if (!input || !summary) return null;
  const counted =
    (summary.added !== undefined && summary.added !== 0) ||
    (summary.removed !== undefined && summary.removed !== 0);
  return (
    <RecordButton
      title={t("worktree.open", { count: summary.files })}
      onClick={(event) => {
        context.signal.throwIfAborted();
        input.openView(event.currentTarget);
      }}
    >
      <RecordSummary
        icon={FileDiff}
        title={t("comparison.all")}
        description={
          visible && context.workspace?.workspaceId && context.sessionId ? (
            <WorktreeReviewStatus
              workspaceId={context.workspace.workspaceId}
              context={context}
              viewedFiles={viewedFiles}
              t={t}
              fileCount={summary.files}
            />
          ) : (
            t("worktree.files", { count: summary.files })
          )
        }
      />
      {counted && <DiffStat added={summary.added} removed={summary.removed} />}
    </RecordButton>
  );
}

const worktreeQuery: Query = { mode: "all" };

function WorktreeReviewStatus({
  workspaceId,
  context,
  viewedFiles,
  t,
  fileCount,
}: {
  context: WorkspaceComponentProps<"changes">["context"];
  workspaceId: string;
  viewedFiles: ViewedFileStore;
  t: ReturnType<typeof useTranslator>;
  fileCount: number;
}) {
  const workspace = useMemo(() => ({ workspaceId }), [workspaceId]);
  const scope = viewedFilesScope(context.sessionId, workspaceId);
  const viewed = useSyncExternalStore(viewedFiles.subscribe, () =>
    viewedFiles.read(scope),
  );
  const { runtime, signal, track } = context;
  const { read, observationFailed } = useDiffRead({
    runtime,
    signal,
    track,
    workspace,
    query: worktreeQuery,
    visible: true,
  });
  const progress = observationFailed
    ? undefined
    : worktreeReviewProgress(read, viewed?.all);
  return (
    <span role="status">
      {progress
        ? t("review.remaining", progress)
        : t("worktree.files", { count: fileCount })}
    </span>
  );
}
