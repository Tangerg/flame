import { summarizeWorkingTreeChanges } from "./workingTreeChanges";
import { useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  type PluginComponentProps,
  type WorkspaceChangesActionInput,
  failureText,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  DiffStat,
  FilterBar,
  isImeKey,
  Metadata,
  Panel,
  PanelHeader,
  SearchField,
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
  type Selection,
  diffWorkspace,
  fileNavigation,
  presentDiff,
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
  DiffReaderHeading,
  DiffReaderToolbar,
  type DiffLayout,
  DiffScopeToolbar,
} from "./diffViews";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function WorkspaceDiff({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const {
    runtime,
    workspace: capturedWorkspace,
    signal: componentSignal,
    track,
  } = context;
  const workspace = useMemo(
    () => diffWorkspace(capturedWorkspace),
    [capturedWorkspace],
  );
  const [query, setQuery] = useState<Query>(() => ({
    mode: "worktree",
    ...(workspace.focusPath ? { path: workspace.focusPath } : {}),
  }));
  const timeFormat = useMemo(
    () => new Intl.DateTimeFormat(locale, { timeStyle: "medium" }),
    [locale],
  );
  const [filter, setFilter] = useState("");
  const [layout, setLayout] = useState<DiffLayout>("unified");
  const [selection, setSelection] = useState<Selection>(() =>
    workspace.focusPath
      ? { view: "file", path: workspace.focusPath, returnTo: "source" }
      : { view: "files", path: null },
  );

  const bodyViewport = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const refreshButton = useRef<HTMLButtonElement>(null);
  const overviewScroll = useRef(0);
  const lastFocus = useRef<HTMLElement>(null);
  const pendingFocus = useRef<PendingFocus | null>(null);

  const { read, refresh } = useDiffRead({
    runtime,
    signal: componentSignal,
    track,
    workspace,
    query,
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
  const patchActions = {
    copy: t("patch.copy", { count: files.length }),
    wrap: t("patch.wrap"),
    unwrap: t("patch.unwrap"),
  };
  const copyPatch = useCopy(
    accepted?.diff.visual.patch ?? "",
    patchActions.copy,
  );
  const showingReader = file !== undefined;
  const currentRead = !read.loading && !read.error && accepted?.query === query;
  const acceptedStatus = accepted
    ? t(
        currentRead
          ? `status.loaded.${accepted.query.mode}`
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

  return (
    <Panel
      bodyViewportRef={bodyViewport}
      bodyScrollKey={bodyScrollKey}
      label={t("panel.title")}
      onFocusCapture={(event) => {
        lastFocus.current = event.target;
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
            <>
              <DiffReaderToolbar
                t={t}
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
                returnsToFiles={returnsToFiles}
                onShowFiles={showFiles}
                onRefresh={() => void refresh()}
              />
              {file && (
                <DiffReaderHeading
                  t={t}
                  file={file}
                  heading={heading}
                  readable={readableRendering !== undefined}
                  layout={layout}
                  onLayout={setLayout}
                  patchActions={patchActions}
                  onCopy={() => void copyPatch()}
                />
              )}
            </>
          ) : hasFiles ? (
            <FilterBar
              label={t("controls.label")}
              search={
                <SearchField
                  ref={search}
                  aria-label={t("filter.label")}
                  placeholder={t("filter.placeholder")}
                  value={filter}
                  onChange={(event) => filterFiles(event.target.value)}
                  onClear={() => filterFiles("")}
                  clearLabel={t("filter.clear")}
                />
              }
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
        acceptedStatus={showingReader ? acceptedStatus : undefined}
        partial={hasFiles && truncated}
      />
      {accepted && (
        <>
          <DiffManifestNotices
            t={t}
            truncated={truncated}
            hasFiles={hasFiles}
            missingFile={missingFile}
          />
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
            />
          )}
          <DiffDetails
            t={t}
            accepted={accepted}
            root={workspace.ref.path}
            timeFormat={timeFormat}
          />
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
  const labelId = useId();
  const t = useTranslator(CATALOGS, locale);
  const summary = summarizeWorkingTreeChanges(input?.changes);
  if (!input || !summary) return null;
  const counted =
    (summary.added !== undefined && summary.added !== 0) ||
    (summary.removed !== undefined && summary.removed !== 0);
  return (
    <Button
      size="sm"
      chip
      // Line counts are figures; a file count is a phrase in the body face.
      face={counted ? "mono" : "text"}
      title={t("worktree.open", { count: summary.files })}
      aria-labelledby={`${labelId} ${labelId}-value`}
      onClick={(event) => {
        context.signal.throwIfAborted();
        input.openView(event.currentTarget);
      }}
    >
      <span id={labelId} className="sr-only">
        {t("worktree.open", { count: summary.files })}
      </span>
      {counted ? (
        <DiffStat
          id={`${labelId}-value`}
          added={summary.added}
          removed={summary.removed}
        />
      ) : (
        <span id={`${labelId}-value`}>
          {t("worktree.files", { count: summary.files })}
        </span>
      )}
    </Button>
  );
}
