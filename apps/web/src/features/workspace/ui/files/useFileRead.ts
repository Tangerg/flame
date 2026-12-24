import { useLayoutEffect, useMemo } from "react";
import {
  isWorkspaceResolving,
  resolvedWorkspaceCwd,
  resolvedWorkspaceId,
  type ActiveSessionWorkspaceSelection,
} from "@/features/agent/public/session";
import {
  type WorkspaceFileMode,
  type WorkspaceFileViewer,
} from "@/features/workspace/application/navigationState";
import { useWorkspaceReadFile } from "@/features/workspace/application/workspaceQueries";
import { useWorkspace } from "@/features/workspace/public/workspace";

// A part that is opened for a line starts a little above it.
const LEAD = 100;

function partFrom(line: number): number | undefined {
  return line > LEAD ? line - LEAD : undefined;
}

/** Reads the whole file, or the part around the line when one read cannot hold it. */
export function useFileRead(
  workspace: ActiveSessionWorkspaceSelection,
  viewer: WorkspaceFileViewer,
  folderVisitId: string | undefined,
) {
  const { navigation, errors } = useWorkspace();
  const { intent, from } = viewer;
  const { path, line, endLine = line } = intent;
  const workspaceId = resolvedWorkspaceId(workspace);
  const cwd = resolvedWorkspaceCwd(workspace);
  const request = workspaceId ? { workspaceId, cwd, path, startLine: from } : undefined;
  const { data, error, isPending, isFetching, refetch } = useWorkspaceReadFile(request);
  const elsewhere =
    from === undefined && data?.moreAfter === true && line > data.endLine
      ? partFrom(line)
      : undefined;

  const update = (change: (current: WorkspaceFileViewer) => WorkspaceFileViewer) =>
    navigation.updateFileViewer(intent, change, folderVisitId);
  useLayoutEffect(() => {
    if (elsewhere === undefined) return;
    navigation.updateFileViewer(
      intent,
      (current) => ({ ...current, from: elsewhere, place: {} }),
      folderVisitId,
    );
  }, [elsewhere, intent, navigation, folderVisitId]);

  const openPart = (start?: number) =>
    update(() => ({ intent: { path, line: 0 }, from: start, place: {} }));
  const target = useMemo(
    () => (line > 0 ? { start: line, end: endLine } : undefined),
    [line, endLine],
  );
  const file = elsewhere === undefined ? data : undefined;
  return {
    cwd,
    file,
    target,
    error,
    unsupported: errors.isUnsupportedFile(error),
    loading:
      isWorkspaceResolving(workspace) ||
      elsewhere !== undefined ||
      (request !== undefined && isPending),
    refreshing: isFetching,
    // A part that cannot be read may be past the end of a file that got shorter.
    retry: () => (from === undefined ? void refetch() : openPart()),
    openPart,
    goToLine(line: number) {
      const shown = file && line >= file.startLine && (line <= file.endLine || !file.moreAfter);
      update((current) => ({
        ...current,
        intent: { path, line },
        from: shown ? current.from : partFrom(line),
        place: {},
      }));
    },
    showAs: (mode: WorkspaceFileMode) =>
      update((current) => (current.mode === mode ? current : { ...current, mode })),
  };
}
