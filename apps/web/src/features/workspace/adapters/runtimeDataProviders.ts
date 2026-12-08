import { type Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER, requiredParams, pageData } from "@/extensions/dataProvider";
import { type FlameClient, type WorkspaceFileChange as RpcFileChange } from "@flame/runtime-client";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { type RuntimeStream } from "@/features/connection/public/services";
import {
  WORKSPACE_CHECKOUT_KEY,
  WORKSPACE_FOLDERS_KEY,
  WORKSPACE_FILES_CHANGED_KEY,
  WORKSPACE_LIST_FILES_KEY,
  WORKSPACE_READ_FILE_KEY,
  type WorkspaceCheckoutQuery,
  type WorkspaceFileChangesQuery,
  type WorkspaceListFilesQuery,
  type WorkspaceReadFileQuery,
  type WorkspaceFileChange as WorkspaceFileChangeSummary,
  type WorkspaceFolderSummary,
} from "@/features/workspace/application/workspaceQueries";
export function registerWorkspaceDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
  connectionGeneration: RuntimeStream["connectionGeneration"],
): void {
  const workspace = (cwd: string | undefined, signal: AbortSignal | undefined) =>
    runtimeClient().workspaces.open(cwd ? { path: cwd } : undefined, signal);
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_FOLDERS_KEY,
    fetcher: async (_params, signal): Promise<WorkspaceFolderSummary[]> => {
      const folders = await pageData(runtimeClient().workspaces.list(signal));
      const labels = workspaceLabels(folders.map(({ workspace }) => workspace.ref.path));
      return folders.map(({ workspace, name, sessionCount }) => ({
        id: workspace.ref.path,
        name: labels.get(workspace.ref.path) ?? name,
        sessionCount,
        ...(workspace.availability === "missing" ? { cwdMissing: true } : {}),
      }));
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_CHECKOUT_KEY,
    fetcher: async (params, signal) => {
      const { path } = requiredParams<WorkspaceCheckoutQuery>(WORKSPACE_CHECKOUT_KEY, params);
      const result = await runtimeClient().workspace({ path }).checkout.get(signal);
      return result.checkout ?? null;
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_FILES_CHANGED_KEY,
    fetcher: async (params, signal) => {
      const resources = await workspace(
        (params as WorkspaceFileChangesQuery | undefined)?.cwd,
        signal,
      );
      return (await pageData(resources.changes.list(signal))).map(toWorkspaceFileChangeSummary);
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_LIST_FILES_KEY,
    fetcher: async (params, signal) => {
      const { cwd, ...query } = requiredParams<WorkspaceListFilesQuery>(
        WORKSPACE_LIST_FILES_KEY,
        params,
      );
      const resources = await workspace(cwd, signal);
      const page = await resources.files.list(query, signal);
      return {
        ...page,
        data: page.data.map((entry) => ({
          path: entry.path,
          name: entry.name,
          type: entry.type,
          sizeBytes: entry.sizeBytes,
        })),
      };
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_READ_FILE_KEY,
    fetcher: async (params, signal) => {
      const { cwd, ...query } = requiredParams<WorkspaceReadFileQuery>(
        WORKSPACE_READ_FILE_KEY,
        params,
      );
      const connection = connectionGeneration();
      const resources = await workspace(cwd, signal);
      // Runtime clamps this request to its own maximum, which admits a complete legal line.
      const { startLine, endLine, ...file } = await resources.files.read(
        { ...query, maxBytes: Number.MAX_SAFE_INTEGER },
        signal,
      );
      if (startLine === undefined || endLine === undefined) {
        throw new Error("workspace file read omitted its served line window");
      }
      return { file: { ...file, startLine, endLine }, connection };
    },
  });
}

const FILE_CHANGE: Record<RpcFileChange["status"], WorkspaceFileChangeSummary["change"]> = {
  added: "add",
  untracked: "add",
  modified: "mod",
  renamed: "renamed",
  deleted: "del",
};

function toWorkspaceFileChangeSummary(change: RpcFileChange): WorkspaceFileChangeSummary {
  return {
    path: change.path,
    change: FILE_CHANGE[change.status],
    ...(change.previousPath ? { previousPath: change.previousPath } : {}),
    added: change.added,
    removed: change.removed,
    binary: change.binary,
  };
}
