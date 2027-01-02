import { absoluteWorkspacePath, basename, workspaceFilePath } from "@/lib/path";

import type { Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import type { FlameClient } from "@flame/runtime-client";
import { distinctPathSuffixes } from "@flame/ui/distinct-names";
import {
  WORKSPACE_CHECKOUT_KEY,
  WORKSPACE_FOLDERS_KEY,
  WORKSPACE_FILES_CHANGED_KEY,
  WORKSPACE_LIST_FILES_KEY,
  WORKSPACE_READ_FILE_KEY,
  type WorkspaceCheckoutQuery,
  type WorkspaceFileContent,
  type WorkspaceFileChangesQuery,
  type WorkspaceListFilesQuery,
  type WorkspaceReadFileQuery,
  type WorkspaceFolderSummary,
} from "@/features/workspace/application/workspaceQueries";
import {
  isFileAffected,
  isListingAffected,
  isWorkspaceAffected,
} from "@/features/workspace/domain/changedFiles";
export function registerWorkspaceDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
): void {
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_FOLDERS_KEY,
    follows: ["workspaces"],
    fetcher: async (_params, signal): Promise<WorkspaceFolderSummary[]> => {
      const folders = await runtimeClient().workspaces.list({}, signal).autoPagingToArray();
      const labels = distinctPathSuffixes(
        folders.flatMap(({ root, kind }) =>
          kind !== "task" && root.hostPath ? [root.hostPath] : [],
        ),
      );
      return folders.map(({ id, kind, root, state, name, sessionCount }) => ({
        id,
        kind,
        path: root.hostPath,
        name: kind === "task" ? name : (labels.get(root.hostPath ?? id) ?? name),
        sessionCount,
        ...(state !== "ready" ? { cwdMissing: true } : {}),
      }));
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: WORKSPACE_CHECKOUT_KEY,
    follows: ["workspace"],
    isAffected: isWorkspaceAffected,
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
    follows: ["workspace"],
    isAffected: isWorkspaceAffected,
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
    follows: ["workspace"],
    isAffected: isListingAffected,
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
    follows: ["workspace"],
    isAffected: isFileAffected,
    fetcher: async (params, signal): Promise<WorkspaceFileContent> => {
      const { workspaceId, cwd, path, startLine } = requiredParams<WorkspaceReadFileQuery>(
        WORKSPACE_READ_FILE_KEY,
        params,
      );
      const read = await runtimeClient().files.read(
        {
          workspaceId,
          path: workspaceFilePath(cwd, path),
          mode: "text",
          firstLine: startLine,
          byteLimit: Number.MAX_SAFE_INTEGER,
        },
        signal,
      );
      if (read.text === undefined || read.firstLine === undefined || read.lastLine === undefined) {
        throw new Error("workspace file read omitted its served line window");
      }
      return {
        source: { workspaceId, path: read.path, version: read.version },
        version: {
          path: cwd ? absoluteWorkspacePath(cwd, read.path) : read.path,
          sha256: read.sha256,
        },
        content: read.text,
        startLine: read.firstLine,
        endLine: read.lastLine,
        moreAfter: BigInt(read.range.end) < BigInt(read.bytes),
      };
    },
  });
}
