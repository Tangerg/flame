import { useMemo, useSyncExternalStore } from "react";
import { FileDiff } from "@flame/icons/react";
import {
  defineComponent,
  type WorkspaceComponentProps,
  type WorkspaceComponentContext,
  type WorkspaceChangesActionInput,
  useTranslator,
} from "@flame/component-sdk";
import {
  DiffStat,
  RecordButton,
  RecordSummary,
  useContentVisible,
} from "@flame/ui";
import { ChangesView, type Bookmark, type Review } from "./ChangesView";
import { diffWorkspace, useDiffRead, worktreeReviewProgress } from "./diffRead";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
import {
  captureViewedFiles,
  viewedFilesScope,
  type ViewedFileStore,
} from "./viewedFiles";
import type { VisualDiff } from "./visualDiff";
import { summarizeWorkingTreeChanges } from "./workingTreeChanges";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export const WorkspaceDiff = defineComponent<
  unknown,
  unknown,
  WorkspaceComponentContext<"changes">
>((source) => {
  const bookmarks = new Map<string, Bookmark>();
  const reviews = new Map<string, Review>();
  const comparisons = new Map<string, VisualDiff>();
  const viewedFiles = captureViewedFiles(source);
  source.signal.addEventListener(
    "abort",
    () => {
      bookmarks.clear();
      reviews.clear();
      comparisons.clear();
    },
    { once: true },
  );
  function keep<Value>(
    kept: Map<string, Value>,
    scope: string,
    value: Value | undefined,
  ) {
    if (source.signal.aborted) return;
    if (value === undefined) kept.delete(scope);
    else kept.set(scope, value);
  }

  return function WorkspaceDiffView({ context, locale }) {
    const t = useTranslator(CATALOGS, locale);
    const workspace = useMemo(
      () => diffWorkspace(context.workspace),
      [context.workspace],
    );
    const scope = viewedFilesScope(context.sessionId, workspace.workspaceId);
    return (
      <ChangesView
        key={scope}
        context={context}
        t={t}
        workspace={workspace}
        bookmark={bookmarks.get(scope)}
        onLeave={(bookmark) => keep(bookmarks, scope, bookmark)}
        review={reviews.get(scope)}
        onReview={(review) => keep(reviews, scope, review)}
        scope={scope}
        viewedFiles={viewedFiles}
        comparisons={comparisons}
      />
    );
  };
});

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
  const count = t("worktree.files", { count: summary.files });
  return (
    <RecordButton
      onClick={(event) => {
        context.signal.throwIfAborted();
        input.openView(event.currentTarget);
      }}
    >
      <RecordSummary
        icon={FileDiff}
        title={t("worktree.title")}
        description={
          visible && context.workspace?.workspaceId && context.sessionId ? (
            <WorktreeReviewStatus
              workspaceId={context.workspace.workspaceId}
              context={context}
              viewedFiles={viewedFiles}
              t={t}
              count={count}
            />
          ) : (
            count
          )
        }
      />
      {counted && <DiffStat added={summary.added} removed={summary.removed} />}
    </RecordButton>
  );
}

function WorktreeReviewStatus({
  workspaceId,
  context,
  viewedFiles,
  t,
  count,
}: {
  context: WorkspaceComponentProps<"changes">["context"];
  workspaceId: string;
  viewedFiles: ViewedFileStore;
  t: ReturnType<typeof useTranslator>;
  count: string;
}) {
  const scope = viewedFilesScope(context.sessionId, workspaceId);
  const viewed = useSyncExternalStore(viewedFiles.subscribe, () =>
    viewedFiles.read(scope),
  );
  const { runtime, signal, track } = context;
  const { read, observationFailed } = useDiffRead({
    runtime,
    signal,
    track,
    workspaceId,
    mode: "all",
    visible: true,
  });
  const progress = observationFailed
    ? undefined
    : worktreeReviewProgress(read, viewed?.all);
  return (
    <span role="status">
      {progress?.viewed ? t("worktree.viewed", progress) : count}
    </span>
  );
}
