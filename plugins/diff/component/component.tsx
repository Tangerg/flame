import { FileDiff } from "@flame/icons/react";
import {
  defineComponent,
  type ComponentSource,
  type WorkspaceComponentProps,
  type WorkspaceComponentContext,
  type WorkspaceChangesActionInput,
  useTranslator,
} from "@flame/component-sdk";
import { DiffStat, GlanceRow } from "@flame/ui";
import { ChangesView, type Bookmark } from "./ChangesView";
import { diffWorkspace } from "./diffRead";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
import type { Review } from "./useComments";
import { captureViewedFiles, viewedFilesScope } from "./viewedFiles";
import type { VisualDiff } from "./visualDiff";
import { summarizeWorkingTreeChanges } from "./workingTreeChanges";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export const WorkspaceDiff = defineComponent<
  unknown,
  unknown,
  WorkspaceComponentContext<"changes">
>((source) => {
  const kept = captureReadings(source);
  return (props) => <WorkspaceDiffView {...props} kept={kept} />;
});

/** What the reader has left on the page of each Session and workspace. */
function captureReadings(source: ComponentSource) {
  const bookmarks = new Map<string, Bookmark>();
  const reviews = new Map<string, Review>();
  const comparisons = new Map<string, VisualDiff>();
  source.signal.addEventListener(
    "abort",
    () => {
      bookmarks.clear();
      reviews.clear();
      comparisons.clear();
    },
    { once: true },
  );
  return {
    bookmarks,
    reviews,
    comparisons,
    viewedFiles: captureViewedFiles(source),
    keep<Value>(
      kept: Map<string, Value>,
      scope: string,
      value: Value | undefined,
    ) {
      if (source.signal.aborted) return;
      if (value === undefined) {
        kept.delete(scope);
      } else {
        kept.set(scope, value);
      }
    },
  };
}

function WorkspaceDiffView({
  context,
  locale,
  kept: { bookmarks, reviews, comparisons, viewedFiles, keep },
}: WorkspaceComponentProps<"changes"> & {
  kept: ReturnType<typeof captureReadings>;
}) {
  const t = useTranslator(CATALOGS, locale);
  const workspace = diffWorkspace(context.workspace);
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
}

export const WorktreeChanges = defineComponent<
  unknown,
  unknown,
  WorkspaceComponentContext<"changes">
>(() => (props) => (
  <WorktreeChangesRow
    {...props}
    input={props.input as WorkspaceChangesActionInput | undefined}
  />
));

function WorktreeChangesRow({
  context,
  locale,
  input,
}: WorkspaceComponentProps<"changes", WorkspaceChangesActionInput>) {
  const t = useTranslator(CATALOGS, locale);
  const summary = summarizeWorkingTreeChanges(input?.changes);
  if (!input || !summary) return null;
  const { files, added, removed } = summary;
  return (
    <GlanceRow
      icon={FileDiff}
      label={t("worktree.files", { count: files })}
      meta={(added || removed) && <DiffStat added={added} removed={removed} />}
      onPress={(origin) => {
        context.signal.throwIfAborted();
        input.openView(origin);
      }}
    />
  );
}
