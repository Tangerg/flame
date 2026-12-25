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
import type { ComparisonMode, FileChange } from "@flame/runtime-client/wire";
import {
  failureText,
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
  ReviewNote,
  ReviewNoteEditor,
  Tooltip,
  isFindKey,
  useContentVisible,
  type DiffLineRange,
  type ReviewFile,
  type ReviewNotePlace,
  type ReviewPosition,
  type ReviewReader,
} from "@flame/ui";
import { motion } from "@flame/ui/tokens.stylex";
import { ChangesToolbar } from "./ChangesToolbar";
import {
  commentsText,
  commentSubject,
  placeComment,
  type CommentPlace,
  type CommentSubject,
  type ReviewComment,
} from "./comments";
import { useDiffRead, viewedPaths, type diffWorkspace } from "./diffRead";
import type { ViewedFileStore } from "./viewedFiles";
import type { VisualDiff } from "./visualDiff";

/** Comments wait in the draft as one reference. They last as long as it does. */
export interface Review {
  readonly id: string;
  readonly comments: readonly ReviewComment[];
}

interface Editing extends CommentSubject {
  readonly id: string;
}

/** Where the reader left the page. */
export interface Bookmark {
  readonly mode: ComparisonMode;
  readonly split: boolean;
  readonly folds: ReadonlyMap<string, boolean>;
  readonly focusRevision: bigint;
  readonly editing?: Editing;
  readonly written: string;
  readonly position?: ReviewPosition;
}

const NO_FOLDS: ReadonlyMap<string, boolean> = new Map();
const NO_FILES: readonly ReviewFile[] = [];
const NO_COMMENTS: readonly ReviewComment[] = [];
const unobserved = () => () => undefined;

function fileStatus(t: Translate, change: FileChange, readable: boolean) {
  if (change.kind === "conflict") return t("file.conflict");
  if (change.kind === "deleted") return t("file.deleted");
  if (change.nonUtf8) return t("file.unreadable");
  if (change.binary) return t("file.binary");
  if (change.kind === "added" || change.kind === "untracked")
    return t("file.added");
  if (!readable && change.kind === "modified") return t("file.sameLines");
}

export function ChangesView({
  context,
  t,
  workspace,
  bookmark,
  onLeave,
  review: heldReview,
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
  const references = context.composer?.references;
  const visible = useContentVisible();
  const [mode, setMode] = useState<ComparisonMode>(bookmark?.mode ?? "all");
  const [split, setSplit] = useState(bookmark?.split ?? false);
  const [folds, setFolds] = useState(bookmark?.folds ?? NO_FOLDS);
  const [review, setReview] = useState(heldReview);
  const [editing, setEditing] = useState(bookmark?.editing);
  const [refreshing, setRefreshing] = useState(false);
  const [problem, setProblem] = useState<"comment" | "terminal">();
  const written = useRef(bookmark?.written ?? "");
  const focusing = useRef<string>(undefined);
  const reader = useRef<ReviewReader>(null);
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

  const attached = useSyncExternalStore(
    references?.subscribe ?? unobserved,
    () => review !== undefined && references?.has(review.id) === true,
  );
  const comments = attached && review ? review.comments : NO_COMMENTS;

  const { places, notes, subject } = useMemo(() => {
    const places = new Map<string, CommentPlace>();
    const notes = new Map<string, ReviewNotePlace[]>();
    let subject: { path: string; lines: DiffLineRange } | undefined;
    if (accepted) {
      const written = comments.filter(({ id }) => id !== editing?.id);
      for (const comment of [...written, ...(editing ? [editing] : [])]) {
        if (comment.mode !== accepted.comparison.mode) continue;
        const place = placeComment(accepted, comment);
        if (!place) continue;
        places.set(comment.id, place);
        const { path, lines } = place;
        notes.set(path, [
          ...(notes.get(path) ?? []),
          { id: comment.id, lines },
        ]);
        if (comment === editing && lines) subject = { path, lines };
      }
    }
    return { places, notes, subject };
  }, [accepted, comments, editing]);

  const files = useMemo(
    () =>
      accepted?.files.map((change): ReviewFile => {
        const { path, oldPath, kind, addedLines, deletedLines } = change;
        const patch = accepted.patches.get(path);
        const readable = patch !== undefined && patch.file.hunks.length > 0;
        const finished = done?.has(path) ?? false;
        return {
          path,
          patch: readable ? patch.source : undefined,
          collapsed: folds.get(path) ?? (finished || kind === "deleted"),
          notes: notes.get(path),
          status: fileStatus(t, change, readable),
          added: addedLines,
          removed: deletedLines,
          previous:
            oldPath === undefined
              ? undefined
              : { path: oldPath, label: t("file.renamed") },
          done: finished,
        };
      }) ?? NO_FILES,
    [accepted, done, folds, notes, t],
  );

  const fold = useCallback(
    (path: string, folded: boolean | undefined) =>
      setFolds((current) => {
        const next = new Map(current);
        if (folded === undefined) next.delete(path);
        else next.set(path, folded);
        return next;
      }),
    [],
  );

  const bookmarked = useRef<() => Bookmark>(undefined);
  useLayoutEffect(() => {
    bookmarked.current = () => ({
      mode,
      split,
      folds,
      focusRevision,
      editing,
      written: written.current,
      position: reader.current?.position() ?? bookmark?.position,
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
  }, [wanted, accepted, read.loading, fold]);

  const put = useCallback(
    (id: string, comments: readonly ReviewComment[]) =>
      accepted !== undefined &&
      references?.put(id, {
        label: t("comment.count", { count: comments.length }),
        text: commentsText(hostPath, comments, accepted),
      }) === true,
    [accepted, hostPath, references, t],
  );
  // The draft says where the comments are now, so it follows lines that move.
  useEffect(() => {
    if (attached && review) put(review.id, review.comments);
  }, [attached, review, put]);

  function keepComments(next: readonly ReviewComment[]): boolean {
    const id = attached && review ? review.id : crypto.randomUUID();
    if (next.length === 0) references?.remove(id);
    else if (!put(id, next)) {
      setProblem("comment");
      return false;
    }
    setProblem(undefined);
    const kept = next.length === 0 ? undefined : { id, comments: next };
    setReview(kept);
    onReview(kept);
    return true;
  }

  function save(comment: Editing, text: string): boolean {
    const next = { ...comment, text };
    return keepComments(
      comments.some(({ id }) => id === comment.id)
        ? comments.map((kept) => (kept.id === comment.id ? next : kept))
        : [...comments, next],
    );
  }

  function edit(next: Editing, text = "") {
    // Starting elsewhere keeps what was being written.
    if (editing && written.current.trim())
      if (!save(editing, written.current.trim())) return;
    written.current = text;
    focusing.current = next.id;
    setEditing(next);
  }

  function closeEditor(id: string, kept: boolean) {
    written.current = "";
    focusing.current = kept ? id : undefined;
    setEditing(undefined);
    if (!kept) reader.current?.focus();
  }

  const latest = useRef({ edit, accepted });
  useLayoutEffect(() => {
    latest.current = { edit, accepted };
  });
  const commentOn = useCallback((path: string, lines?: DiffLineRange) => {
    const { accepted, edit } = latest.current;
    if (!accepted) return;
    // A comment on a whole file is written above its lines, which may have
    // passed while its header stayed.
    if (!lines) reader.current?.showStart(path);
    edit({
      id: crypto.randomUUID(),
      ...commentSubject(accepted, path, lines),
    });
  }, []);
  const canComment = references !== undefined;
  const comment = useMemo(
    () =>
      canComment ? { label: t("comment.add"), select: commentOn } : undefined,
    [canComment, commentOn, t],
  );

  const noteDetail = ({ lines, outdated }: CommentPlace) =>
    outdated
      ? t("comment.outdated")
      : lines && lines.start < lines.end
        ? t("comment.lines", { start: lines.start, end: lines.end })
        : undefined;

  function renderNote(id: string) {
    const place = places.get(id);
    if (!place) return null;
    const kept = comments.find((comment) => comment.id === id);
    const takesFocus = () => {
      const takes = focusing.current === id;
      if (takes) focusing.current = undefined;
      return takes;
    };
    if (editing?.id === id)
      return (
        <ReviewNoteEditor
          key={id}
          detail={noteDetail(place)}
          text={written.current}
          labels={{
            field: t("comment.add"),
            placeholder: t("comment.placeholder"),
            save: t(kept ? "common.save" : "comment.add"),
            cancel: t("common.cancel"),
          }}
          takesFocus={takesFocus}
          onTextChange={(text) => {
            written.current = text;
          }}
          onSave={(text) => {
            if (save(editing, text)) closeEditor(id, true);
          }}
          onCancel={() => closeEditor(id, kept !== undefined)}
        />
      );
    return (
      kept && (
        <ReviewNote
          key={id}
          detail={noteDetail(place)}
          removal={{
            label: t("comment.remove"),
            remove() {
              keepComments(comments.filter((comment) => comment !== kept));
              reader.current?.focus();
            },
          }}
          takesFocus={takesFocus}
          onEdit={() => {
            const { text, ...subject } = kept;
            edit(subject, text);
          }}
        >
          {kept.text}
        </ReviewNote>
      )
    );
  }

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
          {canComment && patch !== undefined && (
            <Tooltip.Button
              aria-label={t("comment.file")}
              variant="ghost"
              size="sm"
              isIconOnly
              onClick={() => {
                fold(path, false);
                commentOn(path);
              }}
            >
              <Icon glyph={MessagePlus} />
            </Tooltip.Button>
          )}
        </>
      );
    },
    [accepted, openFile, canComment, commentOn, fold, t],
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
    if ((await refresh()) && mode === "all" && !signal.aborted)
      workspaceFiles?.refreshChanges();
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
  if (failed && !settled)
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
  else if (!accepted || (!settled && files.length === 0))
    body = <ReviewLoading label={t("common.loading")} />;
  else if (files.length === 0)
    body = (
      <div role="status" style={CENTERED}>
        <EmptyState icon={FileDiff} title={t("empty")} />
      </div>
    );
  else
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
          ref={reader}
          label={t("panel.title")}
          files={files}
          layout={split ? "split" : "unified"}
          actions={actions}
          mark={mark}
          onCollapsedChange={fold}
          renderNote={renderNote}
          subject={subject}
          comment={comment}
          position={bookmark?.position}
        />
      </div>
    );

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
            onJump={(path) => {
              reader.current?.focus();
              reader.current?.reveal(path);
            }}
            onFind={find}
            split={split}
            onSplit={setSplit}
            refreshing={refreshing}
            onRefresh={() => void refreshNow()}
            onFoldAll={(folded) =>
              setFolds(new Map(files.map(({ path }) => [path, folded])))
            }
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
