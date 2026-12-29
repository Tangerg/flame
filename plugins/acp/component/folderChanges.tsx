import { useMemo } from "react";
import {
  failureText,
  workspaceReviewFile,
  isErrorType,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { FileDiff } from "@flame/icons/react";
import { readDiff } from "@flame/runtime-client";
import {
  Button,
  EmptyState,
  PanelCenter,
  ReviewBody,
  ReviewLoading,
  type ReviewView,
} from "@flame/ui";

/** What stands uncommitted in the folder that a session works in. */
export function FolderChanges({
  context,
  workspaceId,
  revision,
  view,
  t,
}: {
  context: WorkbenchContext;
  workspaceId: string;
  /** Changes with the work of the agent, which no one else reports. */
  revision: string;
  view: ReviewView;
  t: Translate;
}) {
  const reading = useRuntimeSnapshot(
    context,
    [{ name: "workspace", workspaceId, watchId: "diff" }],
    (signal) =>
      readDiff(
        context.runtime,
        { workspaceId, mode: "all", format: "unified" },
        signal,
      ),
    { subject: workspaceId, refreshOn: revision },
  );
  const changed =
    reading.error === undefined ? reading.value?.files : undefined;
  const files = useMemo(
    () => changed?.map((file) => workspaceReviewFile(file, t)),
    [changed, t],
  );

  if (files && files.length > 0) {
    return <ReviewBody view={view} label={t("part.changes")} files={files} />;
  }
  if (files) return <Alone title={t("changes.none")} />;
  if (reading.error === undefined) {
    return <ReviewLoading label={t("common.loading")} />;
  }
  const isWithoutGit = isErrorType(reading.error, "vcs_unavailable");
  return (
    <Alone
      title={t(isWithoutGit ? "changes.noGit" : "changes.failed")}
      sub={isWithoutGit ? undefined : failureText(reading.error, t)}
      action={
        <Button
          variant="tertiary"
          size="sm"
          isPending={reading.loading}
          onClick={reading.reload}
        >
          {t("common.retry")}
        </Button>
      }
    />
  );
}

/** What stands in the place of the files. */
const Alone = (
  props: Pick<Parameters<typeof EmptyState>[0], "title" | "sub" | "action">,
) => (
  <PanelCenter role="status">
    <EmptyState icon={FileDiff} {...props} />
  </PanelCenter>
);
