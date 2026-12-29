import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { isErrorType } from "@flame/runtime-client";
import type { ComparisonMode } from "@flame/runtime-client/wire";
import {
  failureText,
  workspaceReviewFile,
  type Translate,
  type WorkspaceComponentContext,
} from "@flame/component-sdk";
import { FileDiff, MessagePlus, PanelRight } from "@flame/icons/react";
import {
  Button,
  Checkbox,
  EmptyState,
  Icon,
  Notice,
  Panel,
  PanelHeader,
  ReviewBody,
  ReviewLoading,
  Tooltip,
  isFindKey,
  useContentVisible,
  type ReviewFile,
  type ReviewBookmark,
  useReviewView,
} from "@flame/ui";
import { motion } from "@flame/ui/tokens.stylex";
import { ChangesToolbar } from "./ChangesToolbar";
import { useDiffRead, viewedPaths, type diffWorkspace } from "./diffRead";
import { useComments, type Review, type UnsavedComment } from "./useComments";
import type { ViewedFileStore } from "./viewedFiles";
import type { VisualDiff } from "./visualDiff";

/** Where the reader left the page. */
export interface Bookmark extends ReviewBookmark, UnsavedComment {
  readonly mode: ComparisonMode;
  readonly focusRevision: bigint;
}

const NO_FILES: readonly ReviewFile[] = [];

export function ChangesView({
  context,
  t,
  workspace,
  bookmark,
  onLeave,
  review,
  onReview,
  scope,
  viewedFiles,
  comparisons,
}: {
  context: WorkspaceComponentContext<"changes">;
  t: Translate;
  workspace: ReturnType<typeof diffWorkspace>;
  bookmark: Bookmark | undefined;
  onLeave(bookmark: Bookmark): void;
  review: Review | undefined;
  onReview(review: Review | undefined): void;
  scope: string;
  viewedFiles: ViewedFileStore;
  comparisons: Map<string, VisualDiff>;
}) {
  const { runtime, signal, track, workspaceFiles } = context;
  const { workspaceId, hostPath, focusPath, focusRevision } = workspace;
  const visible = useContentVisible();
  const [mode, setMode] = useState<ComparisonMode>(bookmark?.mode ?? "all");
  const view = useReviewView({ initial: bookmark });
  const { fold, reader } = view;
  const [refreshing, setRefreshing] = useState(false);
  const [problem, setProblem] = useState<"comment" | "terminal">();
  const { read, refresh, observationFailed } = useDiffRead({
    runtime,
    signal,
    track,
    workspaceId,
    mode,
    visible,
    kept: comparisons,
  });
  const accepted = read.accepted;
  const settled = accepted?.comparison.mode === mode;
  const failure = read.error?.mode === mode ? read.error : undefined;

  // Opening the page for a file looks for it once, among everything uncommitted.
  const [focus, setFocus] = useState<{
    revision?: bigint;
    path?: string;
    missing?: string;
  }>({ revision: bookmark?.focusRevision });
  if (focus.revision !== focusRevision) {
    setFocus({ revision: focusRevision, path: focusPath || undefined });
    if (focusPath) setMode("all");
  }

  const viewed = useSyncExternalStore(viewedFiles.subscribe, () =>
    viewedFiles.read(scope),
  );
  const done = useMemo(
    () => accepted && viewedPaths(accepted, viewed?.[accepted.comparison.mode]),
    [accepted, viewed],
  );

  const { comment, notes, subject, renderNote, unsaved } = useComments({
    references: context.composer?.references,
    hostPath,
    accepted,
    view,
    review,
    onReview,
    unsaved: bookmark,
    onRefusal: (refused) => setProblem(refused ? "comment" : undefined),
    t,
  });

  const files = useMemo(
    () =>
      accepted?.files.map((change): ReviewFile => {
        const { path } = change;
        const file = workspaceReviewFile(
          { change, text: accepted.patches.get(path)?.source },
          t,
        );
        const finished = done?.has(path) ?? false;
        return {
          ...file,
          collapsed: finished || file.collapsed,
          notes: notes.get(path),
          done: finished,
        };
      }) ?? NO_FILES,
    [accepted, done, notes, t],
  );

  const bookmarked = useRef<() => Bookmark>(undefined);
  useLayoutEffect(() => {
    bookmarked.current = () => ({
      mode,
      ...view.bookmark(),
      focusRevision,
      ...unsaved(),
    });
  });
  const leave = useRef(onLeave);
  useLayoutEffect(() => {
    const leaving = leave.current;
    return () => leaving(bookmarked.current!());
  }, []);

  const wanted = settled ? focus.path : undefined;
  useEffect(() => {
    if (wanted === undefined || !accepted) return;
    const file = accepted.files.find(
      ({ path, oldPath }) => path === wanted || oldPath === wanted,
    );
    // The read that is under way may still find it.
    if (!file && read.loading) return;
    setFocus(({ revision }) => ({
      revision,
      missing: file ? undefined : wanted,
    }));
    if (!file) return;
    fold(file.path, false);
    reader.current?.reveal(file.path);
  }, [wanted, accepted, read.loading, fold, reader]);

  const openFile = workspaceFiles?.open;
  const actions = useCallback(
    ({ path, patch }: ReviewFile) => {
      const deleted = accepted?.files.some(
        (file) => file.path === path && file.kind === "deleted",
      );
      return (
        <>
          {openFile && !deleted && (
            <Tooltip.Button
              aria-label={t("file.open")}
              variant="ghost"
              size="sm"
              isIconOnly
              onClick={(event) => openFile(path, event.currentTarget)}
            >
              <Icon glyph={PanelRight} />
            </Tooltip.Button>
          )}
          {comment && patch !== undefined && (
            <Tooltip.Button
              aria-label={t("comment.file")}
              variant="ghost"
              size="sm"
              isIconOnly
              onClick={() => {
                fold(path, false);
                comment.select(path);
              }}
            >
              <Icon glyph={MessagePlus} />
            </Tooltip.Button>
          )}
        </>
      );
    },
    [accepted, openFile, comment, fold, t],
  );

  const mark = useCallback(
    ({ path, done = false }: ReviewFile) => {
      const patch = accepted?.patches.get(path)?.source;
      return (
        accepted &&
        patch !== undefined && (
          <Tooltip>
            <Checkbox
              aria-label={t("file.viewed")}
              checked={done}
              onCheckedChange={(checked) => {
                fold(path, undefined);
                viewedFiles.update(
                  scope,
                  accepted.comparison.mode,
                  path,
                  checked
                    ? { comparison: accepted.comparison, patch }
                    : undefined,
                );
              }}
            />
            <Tooltip.Content>{t("file.viewed")}</Tooltip.Content>
          </Tooltip>
        )
      );
    },
    [accepted, fold, scope, t, viewedFiles],
  );

  async function refreshNow() {
    setRefreshing(true);
    if ((await refresh()) && mode === "all" && !signal.aborted) {
      workspaceFiles?.refreshChanges();
    }
    setRefreshing(false);
  }

  const find = () => reader.current?.find?.();

  function openTerminal() {
    setProblem(undefined);
    workspaceFiles?.openTerminal?.().catch(() => setProblem("terminal"));
  }

  const withoutGit =
    failure !== undefined && isErrorType(failure.cause, "vcs_unavailable");
  const failed = failure && {
    title: t(
      !withoutGit
        ? "read.failed"
        : mode === "base"
          ? "read.noBase"
          : "read.noGit",
    ),
    detail: withoutGit
      ? undefined
      : failureText(failure.cause, t, t("read.failedDetail")),
  };
  const shown = settled || !failed;
  const retry = {
    label: t("common.retry"),
    isPending: read.loading,
    onClick: () => void refreshNow(),
  };

  let body;
  if (failed && !settled) {
    body = (
      <div role="alert" style={CENTERED}>
        <EmptyState
          icon={FileDiff}
          title={failed.title}
          sub={failed.detail && <span data-copyable="">{failed.detail}</span>}
          action={
            <Button
              variant="tertiary"
              size="sm"
              isPending={retry.isPending}
              onClick={retry.onClick}
            >
              {retry.label}
            </Button>
          }
        />
      </div>
    );
  } else if (!accepted || (!settled && files.length === 0)) {
    body = <ReviewLoading label={t("common.loading")} />;
  } else if (files.length === 0) {
    body = (
      <div role="status" style={CENTERED}>
        <EmptyState icon={FileDiff} title={t("empty")} />
      </div>
    );
  } else {
    body = (
      <div
        inert={!settled}
        aria-busy={!settled}
        style={{
          ...FILLING,
          opacity: settled ? 1 : 0.5,
          transition: `opacity ${motion.med} ${motion.easeOut}`,
        }}
      >
        <ReviewBody
          view={view}
          label={t("panel.title")}
          files={files}
          actions={actions}
          mark={mark}
          renderNote={renderNote}
          subject={subject}
          comment={comment}
        />
      </div>
    );
  }

  return (
    <Panel
      edgeToEdge
      label={t("panel.title")}
      onKeyDown={(event) => {
        if (event.defaultPrevented || !isFindKey(event.nativeEvent)) return;
        event.preventDefault();
        find();
      }}
      header={<PanelHeader size="md" title={t("panel.title")} />}
      controls={
        <>
          <ChangesToolbar
            t={t}
            mode={mode}
            onMode={(next) => {
              setMode(next);
              setFocus(({ revision }) => ({ revision }));
            }}
            accepted={settled ? accepted : undefined}
            files={shown ? files : NO_FILES}
            view={view}
            refreshing={refreshing}
            onRefresh={() => void refreshNow()}
            openTerminal={
              workspaceFiles?.openTerminal ? openTerminal : undefined
            }
          />
          {failed && settled && (
            <Notice status="danger" title={failed.title} action={retry}>
              {failed.detail}
            </Notice>
          )}
          {!failure && observationFailed && (
            <Notice
              status="warning"
              action={{ ...retry, label: t("common.refresh") }}
            >
              {t("read.paused")}
            </Notice>
          )}
          {problem && (
            <Notice status="danger">
              {t(problem === "comment" ? "comment.failed" : "terminal.failed")}
            </Notice>
          )}
          {focus.missing !== undefined &&
            files.length > 0 &&
            !files.some(({ path }) => path === focus.missing) && (
              <Notice>{t("file.unchanged", { path: focus.missing })}</Notice>
            )}
        </>
      }
    >
      {body}
    </Panel>
  );
}

const FILLING = {
  display: "flex",
  flex: 1,
  minWidth: 0,
  minHeight: 0,
} as const;
const CENTERED = {
  display: "grid",
  flex: 1,
  placeContent: "center",
  minHeight: 0,
} as const;
