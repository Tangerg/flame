import { summarizeWorkingTreeChanges } from "./workingTreeChanges";
import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Copy, FileDiff } from "@flame/icons/react";
import {
  defineComponent,
  type PluginComponentProps,
  type WorkspaceChangesActionInput,
  failureText,
  useTranslator,
} from "@flame/component-sdk";
import {
  Checkbox,
  type DiffLineRange,
  DiffStat,
  IconButton,
  isImeKey,
  Metadata,
  Panel,
  PanelHeader,
  RecordButton,
  RecordSummary,
  SearchField,
  useContentVisible,
  useCopy,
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
  type Query,
  type Read,
  type Selection,
  type ViewedFiles,
  diffWorkspace,
  fileNavigation,
  presentDiff,
  reviewProgress,
  useDiffRead,
} from "./diffRead";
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
import { DiffReview } from "./DiffReview";
import { reviewSource, type ReviewNote } from "./reviewFeedback";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

type Workspace = ReturnType<typeof diffWorkspace>;

interface DiffPosition {
  version: string;
  filePath: string | undefined;
  top: number;
}

interface DiffBookmark {
  focusRevision: bigint;
  focusPath: string;
  query: Query;
  filter: string;
  layout: DiffLayout;
  selection: Selection;
  overviewTop: number;
  position: DiffPosition | undefined;
}

export const WorkspaceDiff = defineComponent((source) => {
  const bookmarks = new Map<string, DiffBookmark>();
  const reviews = new Map<string, readonly ReviewNote[]>();
  const viewedFiles = new Map<string, ViewedFiles>();
  source.signal.addEventListener("abort", () => {
    bookmarks.clear();
    reviews.clear();
    viewedFiles.clear();
  }, { once: true });

  return function WorkspaceDiffView({ context, locale }) {
    const workspace = useMemo(
      () => diffWorkspace(context.workspace),
      [context.workspace],
    );
    const scope = JSON.stringify([context.sessionId, workspace.ref.path]);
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
}: PluginComponentProps & {
  workspace: Workspace;
  bookmarks: Map<string, DiffBookmark>;
  reviews: Map<string, readonly ReviewNote[]>;
  viewedFiles: Map<string, ViewedFiles>;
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
  const [query, setQuery] = useState<Query>(() =>
    bookmark?.query ?? {
      mode: "worktree",
      ...(workspace.focusPath ? { path: workspace.focusPath } : {}),
    },
  );
  const timeFormat = useMemo(
    () => new Intl.DateTimeFormat(locale, { timeStyle: "medium" }),
    [locale],
  );
  const [filter, setFilter] = useState(bookmark?.filter ?? "");
  const [layout, setLayout] = useState<DiffLayout>(bookmark?.layout ?? "unified");
  const [notes, setNotes] = useState(() => reviews.get(scope) ?? []);
  const [viewed, setViewed] = useState<ViewedFiles>(() => viewedFiles.get(scope) ?? {});
  const [selection, setSelection] = useState<Selection>(() =>
    bookmark?.selection ??
    (workspace.focusPath
      ? { view: "file", path: workspace.focusPath, returnTo: "source" }
      : { view: "files", path: null }),
  );
  const [changedReader, setChangedReader] = useState<
    { path: string; accepted: Read["accepted"] } | undefined
  >();

  const bodyViewport = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const refreshButton = useRef<HTMLButtonElement>(null);
  const overviewScroll = useRef(bookmark?.overviewTop ?? 0);
  const resume = useRef(bookmark?.position);
  const position = useRef(bookmark?.position);
  const lastFocus = useRef<HTMLElement>(null);
  const pendingFocus = useRef<PendingFocus | null>(null);
  const reviewLine = useRef<(lines: DiffLineRange) => void>(null);
  const openReview = useCallback((lines: DiffLineRange) => reviewLine.current?.(lines), []);

  const { read, refresh, observationFailed } = useDiffRead({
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

  const {
    accepted,
    files,
    hasFiles,
    truncated,
    selected,
    file,
    readableRendering,
    filePatch,
    returnsToFiles,
    readingOverview,
    scoped,
    refreshFailed,
  } = presentDiff(read, selection, query);
  const readFailure = read.error
    ? t(`status.error.${query.mode}`, {
        error: failureText(read.error.cause, t("read.failed")),
      })
    : undefined;
  const retainedFailure = refreshFailed ? readFailure : undefined;
  const missingFile =
    accepted && !selected && selection.path
      ? {
          path: selection.path,
          outcome: t(truncated ? "file.overBudget" : "file.unchanged"),
        }
      : undefined;
  const overviewOutcome = hasFiles ? missingFile?.outcome : undefined;
  const filePath = file?.path;
  const bodyScrollKey = useMemo(
    () => (accepted ? { accepted, filePath, filter } : undefined),
    [accepted, filePath, filter],
  );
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
    <IconButton
      icon={Copy}
      size="sm"
      aria-label={copyLabel}
      onClick={() => void copyPatch()}
    />
  ) : null;
  const currentRead = !read.loading && !read.error && accepted?.query === query;
  const viewedInMode = accepted && viewed[accepted.query.mode];
  const progress = useMemo(
    () => context.sessionId && accepted ? reviewProgress(accepted, viewedInMode) : undefined,
    [accepted, context.sessionId, viewedInMode],
  );
  const fileState = file && progress?.states.get(file.path);
  const viewedAction = accepted && file && fileState && filePatch ? (
    <Checkbox
      label={t("review.viewed")}
      checked={fileState === "viewed"}
      onCheckedChange={(checked) => {
        if (sourceSignal.aborted || componentSignal.aborted) return;
        const entries = new Map(viewedInMode);
        if (checked) {
          entries.set(file.path, { baseline: accepted.diff.baseline, patch: filePatch });
        } else {
          entries.delete(file.path);
        }
        const next = { ...viewed };
        if (entries.size) next[accepted.query.mode] = entries;
        else delete next[accepted.query.mode];
        if (Object.keys(next).length) viewedFiles.set(scope, next);
        else viewedFiles.delete(scope);
        setViewed(next);
      }}
    />
  ) : null;
  const canReview = Boolean(context.sessionId && context.composer);
  const review = canReview ? reviewSource(accepted, file) : undefined;
  const reviewAction = canReview && (review || notes.length > 0) ? (
    <DiffReview
      ref={reviewLine}
      context={context}
      t={t}
      workspace={workspace.ref}
      source={review}
      notes={notes}
      onNotes={(next) => {
        if (sourceSignal.aborted) return;
        if (next.length) reviews.set(scope, next);
        else reviews.delete(scope);
        setNotes(next);
      }}
      onRemoveLast={() => {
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
  const { matching, navigationFiles, index } = fileNavigation(
    files,
    filter,
    file?.path,
  );
  const positionVersion =
    accepted &&
    JSON.stringify([
      accepted.diff.baseline,
      accepted.query,
      file
        ? [file, readableRendering?.file.prevObjectId, readableRendering?.file.newObjectId]
        : [filter, matching, truncated],
    ]);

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
    // A previous viewport position applies only after a fresh read is visible.
    if (visible && body?.clientHeight && accepted && positionVersion !== undefined) {
      const saved = resume.current;
      resume.current = undefined;
      if (saved?.version === positionVersion) {
        body.scrollTop = saved.top;
      } else if (saved && filePath !== undefined && saved.filePath === filePath) {
        setChangedReader({ path: filePath, accepted });
      }
      position.current = { version: positionVersion, filePath, top: body.scrollTop };
    }
    if (!sourceSignal.aborted) {
      bookmarks.set(scope, {
        focusRevision: workspace.focusRevision,
        focusPath: workspace.focusPath,
        query,
        filter,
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
        if (visible && event.target === body && body?.clientHeight && position.current)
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
                  <SearchField
                    ref={search}
                    aria-label={t("filter.label")}
                    placeholder={t("filter.placeholder")}
                    value={filter}
                    onChange={(event) => filterFiles(event.target.value)}
                    onClear={() => filterFiles("")}
                    clearLabel={t("filter.clear")}
                  />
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
            {showingReader ? undefined : acceptedStatus}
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
                    filtered={Boolean(filter) && navigationFiles === matching}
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
        loading={read.loading}
        failure={readFailure}
        partial={hasFiles && truncated}
      />
      {observationFailed && (
        <Metadata role="status">{t("read.manualRefresh")}</Metadata>
      )}
      {accepted && (
        <>
          <DiffManifestNotices
            t={t}
            truncated={truncated}
            hasFiles={hasFiles}
            missingFile={missingFile}
          />
          <DiffDetails
            t={t}
            accepted={accepted}
            acceptedStatus={file ? acceptedStatus : undefined}
            file={file}
            root={workspace.ref.path}
            timeFormat={timeFormat}
          />
          {filePath !== undefined &&
            changedReader?.path === filePath &&
            changedReader.accepted === accepted && (
              <Metadata role="status">{t("reader.updated")}</Metadata>
            )}
          {fileState === "changed" && (
            <Metadata role="status">{t("review.updated")}</Metadata>
          )}
          {hasFiles && (
            <div hidden={showingReader}>
              <DiffOverview
                t={t}
                files={files}
                matching={matching}
                filtered={Boolean(filter)}
                truncated={truncated}
                currentPath={selection.path}
                listRef={list}
                progress={progress}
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

export function WorktreeChanges({
  context,
  locale,
  input,
}: PluginComponentProps<WorkspaceChangesActionInput>) {
  const t = useTranslator(CATALOGS, locale);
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
      <RecordSummary icon={FileDiff} title={t("worktree.files", { count: summary.files })} />
      {counted && <DiffStat added={summary.added} removed={summary.removed} />}
    </RecordButton>
  );
}
