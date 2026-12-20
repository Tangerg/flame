import { absoluteWorkspacePath, basename, workspaceFilePath } from "@/lib/path";

import { type Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { type FlameClient } from "@flame/runtime-client";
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
  type WorkspaceFolderSummary,
} from "@/features/workspace/application/workspaceQueries";
export function registerWorkspaceDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
  connectionGeneration: RuntimeStream["connectionGeneration"],
): void {
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_FOLDERS_KEY,
    fetcher: async (_params, signal): Promise<WorkspaceFolderSummary[]> => {
      const folders = await runtimeClient().workspaces.list({}, signal).autoPagingToArray();
      const labels = workspaceLabels(
        folders.flatMap(({ root }) => (root.hostPath ? [root.hostPath] : [])),
      );
      return folders.map(({ id, root, state, name, sessionCount }) => ({
        id,
        path: root.hostPath,
        name: labels.get(root.hostPath ?? id) ?? name,
        sessionCount,
        ...(state !== "ready" ? { cwdMissing: true } : {}),
      }));
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_CHECKOUT_KEY,
    fetcher: async (params, signal) => {
      const { workspaceId } = requiredParams<WorkspaceCheckoutQuery>(
        WORKSPACE_CHECKOUT_KEY,
        params,
      );
      const runtime = runtimeClient();
      return runtime.workspaces.checkout({ workspaceId }, signal);
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_FILES_CHANGED_KEY,
    fetcher: async (params, signal) => {
      const { workspaceId } = requiredParams<WorkspaceFileChangesQuery>(
        WORKSPACE_FILES_CHANGED_KEY,
        params,
      );
      const runtime = runtimeClient();
      return runtime.changes.list({ workspaceId, mode: "all" }, signal).autoPagingToArray();
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_LIST_FILES_KEY,
    fetcher: async (params, signal) => {
      const { workspaceId, cwd, ...query } = requiredParams<WorkspaceListFilesQuery>(
        WORKSPACE_LIST_FILES_KEY,
        params,
      );
      const client = runtimeClient();
      const { path, ...filters } = query;
      const { items, next, budgetExhausted } = await client.files.list(
        { workspaceId, directory: workspaceFilePath(cwd, path ?? ""), ...filters },
        signal,
      );
      return {
        items: items.map(({ kind, path }) => ({ kind, path, name: basename(path) })),
        next,
        budgetExhausted,
      };
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_READ_FILE_KEY,
    fetcher: async (params, signal) => {
      const { workspaceId, cwd, ...query } = requiredParams<WorkspaceReadFileQuery>(
        WORKSPACE_READ_FILE_KEY,
        params,
      );
      const connection = connectionGeneration();
      const client = runtimeClient();
      const { startLine: firstLine, endLine } = query;
      const lineCount = endLine === undefined ? undefined : endLine - (firstLine ?? 1) + 1;
      const read = await client.files.read(
        {
          workspaceId,
          path: workspaceFilePath(cwd, query.path),
          mode: "text",
          firstLine,
          lineCount,
          // Ask for the advertised maximum so a single legal line fits.
          byteLimit: Number.MAX_SAFE_INTEGER,
        },
        signal,
      );
      if (read.text === undefined || read.firstLine === undefined || read.lastLine === undefined) {
        throw new Error("workspace file read omitted its served line window");
      }
      const path = cwd ? absoluteWorkspacePath(cwd, read.path) : read.path;
      return {
        file: {
          source: { workspaceId, path: read.path, version: read.version },
          version: { path, sha256: read.sha256 },
          content: read.text,
          startLine: read.firstLine,
          endLine: read.lastLine,
          truncated: read.truncated,
          moreAfter: BigInt(read.range.end) < BigInt(read.bytes),
        },
        connection,
      };
    },
  });
}
