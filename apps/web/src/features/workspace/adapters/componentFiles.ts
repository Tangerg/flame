import type { CapturedWorkspaceFiles, ComponentContext } from "@flame/component-sdk";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import type { NotificationFeed } from "@/features/notifications/public/notifications";
import { revealLocalFile } from "@/features/workspace/application/localFileActions";
import {
  useWorkspaceDirectory,
  useWorkspaceFileChanges,
} from "@/features/workspace/application/workspaceQueries";
import type { WorkspaceAccess } from "@/features/workspace/public/workspace";

export function captureWorkspaceFiles(
  workspace: WorkspaceAccess,
  messages: NotificationFeed,
  cwd: string,
  signal: AbortSignal,
  track: ComponentContext["track"],
): CapturedWorkspaceFiles {
  return Object.freeze({
    useDirectory(path: string, visible: boolean) {
      const query = useWorkspaceDirectory({ cwd, path, limit: 100 }, visible && !signal.aborted);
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
      const gitEnabled = useRuntimeCapability("git");
      return useWorkspaceFileChanges(gitEnabled && !signal.aborted ? { cwd } : undefined).data;
    },
    useNavigation: workspace.navigation.useViewMemory,
    setExpandedDirs(expandedDirs: readonly string[]) {
      signal.throwIfAborted();
      workspace.navigation.remember({ expandedDirs });
    },
    open(path: string, origin: HTMLElement) {
      signal.throwIfAborted();
      workspace.navigation.openFile(path, undefined, origin);
    },
    reveal: workspace.local.available()
      ? (path: string) =>
          track(async () => {
            signal.throwIfAborted();
            const result = await revealLocalFile(messages, workspace, cwd, path);
            if (!result.ok) throw new Error(result.error);
          })
      : undefined,
  });
}
