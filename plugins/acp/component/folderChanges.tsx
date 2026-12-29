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
  cwd,
  revision,
  view,
  t,
}: {
  context: WorkbenchContext;
  cwd: string;
  /** Changes with the work of the agent, which no one else reports. */
  revision: string;
  view: ReviewView;
  t: Translate;
}) {
  const { workspaces } = context.runtime;
  const folder = useRuntimeSnapshot(
    context,
    [],
    async (signal) => {
      const { id } = await workspaces.resolve(
        { kind: "hostPath", path: cwd },
        signal,
      );
      return id;
    },
    { subject: cwd },
  );
  const workspaceId = folder.value;
  const reading = useRuntimeSnapshot(
    context,
    workspaceId === undefined
      ? []
      : [{ name: "workspace", workspaceId, watchId: "diff" }],
    async (signal) =>
      workspaceId === undefined
        ? undefined
        : readDiff(
            context.runtime,
            { workspaceId, mode: "all", format: "unified" },
            signal,
          ),
    { subject: workspaceId, refreshOn: revision },
  );
  const changed = reading.value?.files;
  const files = useMemo(
    () => changed?.map((file) => workspaceReviewFile(file, t)),
    [changed, t],
  );
  const failed = folder.error === undefined ? reading : folder;

  if (files && files.length > 0) {
    return <ReviewBody view={view} label={t("part.changes")} files={files} />;
  }
  if (files) return <Alone title={t("changes.none")} />;
  if (failed.error === undefined) {
    return <ReviewLoading label={t("common.loading")} />;
  }
  const isWithoutGit = isErrorType(failed.error, "vcs_unavailable");
  return (
    <Alone
      title={t(isWithoutGit ? "changes.noGit" : "changes.failed")}
      sub={isWithoutGit ? undefined : failureText(failed.error, t)}
      action={
        <Button
          variant="tertiary"
          size="sm"
          isPending={failed.loading}
          onClick={failed.reload}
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
