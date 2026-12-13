import type { CapturedWorkspaceFiles, ComponentContext } from "@flame/component-sdk";
import type { FlameClient } from "@flame/runtime-client";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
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
  signal: AbortSignal,
  track: ComponentContext["track"],
  folderVisitId?: string,
): CapturedWorkspaceFiles {
  const openPreview = workspace.local.available() && workspace.local.openBrowserPreview;
  const openTerminal = workspace.local.available() && workspace.local.openTerminal;
  return Object.freeze<CapturedWorkspaceFiles>({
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

export function observeWorkspaceDiffReads(
  runtime: FlameClient,
  cwd: string,
  componentSignal: AbortSignal,
): FlameClient {
  return {
    ...runtime,
    workspace(ref) {
      const workspace = runtime.workspace(ref);
      if (workspace.ref.path !== cwd) return workspace;
      return {
        ...workspace,
        diff: {
          ...workspace.diff,
          get(params, signal) {
            const mode = params?.mode ?? "worktree";
            const read = workspace.diff.get(params, signal);
            if (mode !== "worktree") return read;
            return read.then((diff) => {
              if (diff.type === "visual" && !componentSignal.aborted && !signal?.aborted) {
                // The comparison can be scoped or truncated. The summary owns its full read.
                void refreshWorkspaceFileChanges(cwd);
              }
              return diff;
            });
          },
        },
      };
    },
  };
}
