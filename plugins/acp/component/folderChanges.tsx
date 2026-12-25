import { useMemo, useRef, useState } from "react";
import {
  failureText,
  isErrorType,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { FileDiff } from "@flame/icons/react";
import { readDiff } from "@flame/runtime-client";
import type { FileChange } from "@flame/runtime-client/wire";
import {
  Button,
  EmptyState,
  PanelCenter,
  ReviewBody,
  ReviewLoading,
  type ReviewFile,
  type ReviewPosition,
  type ReviewReader,
} from "@flame/ui";

type Changed = Awaited<ReturnType<typeof readDiff>>["files"][number];

const NO_FOLDS: ReadonlyMap<string, boolean> = new Map();

/** Where the reader is in the changed files, kept while the talk is read. */
export interface ReviewPlace {
  folds: ReadonlyMap<string, boolean>;
  position?: ReviewPosition;
}

export const FIRST_PLACE: ReviewPlace = { folds: NO_FOLDS };

function statusOf(
  { kind, nonUtf8, binary }: FileChange,
  isReadable: boolean,
  t: Translate,
) {
  if (kind === "conflict") return t("file.conflict");
  if (kind === "deleted") return t("file.deleted");
  if (nonUtf8) return t("file.unreadable");
  if (binary) return t("file.binary");
  if (kind === "added" || kind === "untracked") return t("file.added");
  if (!isReadable && kind === "modified") return t("file.sameLines");
}

function reviewFile(
  { change, text }: Changed,
  folds: ReviewPlace["folds"],
  t: Translate,
): ReviewFile {
  const { path, oldPath, kind, addedLines, deletedLines } = change;
  const patch = text?.includes("\n@@ ") ? text : undefined;
  return {
    path,
    patch,
    collapsed: folds.get(path) ?? kind === "deleted",
    status: statusOf(change, patch !== undefined, t),
    added: addedLines,
    removed: deletedLines,
    previous: oldPath ? { path: oldPath, label: t("file.renamed") } : undefined,
  };
}

/** What stands uncommitted in the folder that a session works in. */
export function FolderChanges({
  context,
  cwd,
  revision,
  place,
  t,
}: {
  context: WorkbenchContext;
  cwd: string;
  /** Changes with the work of the agent, which no one else reports. */
  revision: string;
  place: { current: ReviewPlace };
  t: Translate;
}) {
  const { workspaces } = context.runtime;
  const folder = useRuntimeSnapshot(context, [], async (signal) => {
    const { id } = await workspaces.resolve(
      { kind: "hostPath", path: cwd },
      signal,
    );
    return id;
  });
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
    revision,
  );
  const [folds, setFolds] = useState(place.current.folds);
  const changed = reading.value?.files;
  const files = useMemo(
    () => changed?.map((file) => reviewFile(file, folds, t)),
    [changed, folds, t],
  );
  const reader = useRef<ReviewReader>(null);
  const failed = folder.error === undefined ? reading : folder;

  if (files && files.length > 0)
    return (
      <ReviewBody
        ref={(reading) => {
          reader.current = reading;
          return () => {
            place.current.position = reading?.position();
          };
        }}
        label={t("part.changes")}
        files={files}
        layout="unified"
        onCollapsedChange={(path, isCollapsed) => {
          const next = new Map(folds).set(path, isCollapsed);
          place.current.folds = next;
          setFolds(next);
        }}
        position={place.current.position}
      />
    );
  if (files) return <Alone title={t("changes.none")} />;
  if (failed.error === undefined)
    return <ReviewLoading label={t("common.loading")} />;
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
