import type { CapturedWorkspaceFiles, ComponentContext } from "@flame/component-sdk";
import type { NotificationFeed } from "@/features/notifications/public/notifications";
import {
  refreshWorkspaceFileChanges,
  useWorkspaceDirectory,
  useWorkspaceFileChanges,
} from "@/features/workspace/public/queries";
import { revealLocalPath, type WorkspaceAccess } from "@/features/workspace/public/workspace";

export function captureWorkspaceFiles(
  workspace: WorkspaceAccess,
  messages: NotificationFeed,
  cwd: string,
  workspaceId: string,
  signal: AbortSignal,
  track: ComponentContext["track"],
  folderVisitId?: string,
): CapturedWorkspaceFiles {
  const openPreview = workspace.local.available() && workspace.local.openBrowserPreview;
  const openTerminal = workspace.local.available() && workspace.local.openTerminal;
  return Object.freeze<CapturedWorkspaceFiles>({
    useDirectory(path: string, visible: boolean) {
      const query = useWorkspaceDirectory(
        { workspaceId, cwd, path, limit: 100 },
        visible && !signal.aborted,
      );
      return {
        pages: query.data?.pages,
        isPending: query.isPending,
        isFetching: query.isFetching,
        isFetchingNextPage: query.isFetchingNextPage,
        hasNextPage: query.hasNextPage,
        isError: query.isError,
        isFetchNextPageError: query.isFetchNextPageError,
        error: query.error,
        fetchNextPage: () => query.fetchNextPage(),
        refetch: () => query.refetch(),
      };
    },
    useChanges() {
      return useWorkspaceFileChanges(signal.aborted ? undefined : workspaceId);
    },
    refreshChanges() {
      signal.throwIfAborted();
      void refreshWorkspaceFileChanges(workspaceId);
    },
    useNavigation: () => workspace.navigation.useViewMemory(folderVisitId),
    setExpandedDirs(expandedDirs: readonly string[]) {
      signal.throwIfAborted();
      workspace.navigation.remember({ expandedDirs }, folderVisitId);
    },
    open(path: string, origin: HTMLElement, restoreFocus?: () => boolean, line?: number) {
      signal.throwIfAborted();
      workspace.navigation.openFile(path, line, {
        origin,
        restoreOrigin: restoreFocus && (() => !signal.aborted && restoreFocus()),
        folderVisitId,
      });
    },
    reveal: workspace.local.available()
      ? (path: string) =>
          track(async () => {
            signal.throwIfAborted();
            const result = await revealLocalPath(messages, workspace, cwd, path);
            if (!result.ok) throw new Error(result.error);
          })
      : undefined,
    openBrowserPreview: openPreview
      ? (element, lifetime, update) =>
          track(async () => {
            signal.throwIfAborted();
            return openPreview(element, AbortSignal.any([signal, lifetime]), update);
          })
      : undefined,
    openTerminal: openTerminal
      ? () =>
          track(async () => {
            signal.throwIfAborted();
            await openTerminal(cwd);
          })
      : undefined,
  });
}
