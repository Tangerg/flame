import { useMemo } from "react";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import type { DirectoryEntry } from "@flame/component-sdk";
import type { FileQuote } from "@/features/workspace/public/fileReference";
import { type Files, type Checkout, type FileChange } from "@flame/runtime-client/wire";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { replaceCachedRead } from "@/lib/queryClient";
import { createRuntimeCatalogQuery } from "@/features/connection/public/catalogQuery";
import {
  createPagedDataQuery,
  createParameterizedDataQuery,
  useCachedParameterizedData,
} from "@/extensions/dataQuery";
export interface WorkspaceFolderSummary {
  id: string;
  path?: string;
  name: string;
  sessionCount: number;
  cwdMissing?: boolean;
}

export interface WorkspaceCheckoutQuery {
  workspaceId: string;
  connection: RuntimeConnectionGeneration;
}

export interface WorkspaceFileChangesQuery {
  workspaceId: string;
}

export interface WorkspaceListFilesQuery {
  workspaceId: string;
  cwd?: string;
  path?: string;
  recursive?: boolean;
  nameQuery?: string;
  limit?: number;
  cursor?: string;
}

export type WorkspaceFileEntry = DirectoryEntry;
export interface WorkspaceFilePage extends Pick<Files, "budgetExhausted" | "next"> {
  items: WorkspaceFileEntry[];
}

export interface WorkspaceReadFileQuery {
  path: string;
  workspaceId: string;
  cwd?: string;
  startLine?: number;
  endLine?: number;
}

export interface WorkspaceFileContent {
  source: import("@flame/component-sdk").CapturedFile["source"];
  version: FileQuote;
  content: string;
  truncated: boolean;
  moreAfter: boolean;
  startLine: number;
  endLine: number;
}

export interface WorkspaceFileRead {
  file: WorkspaceFileContent;
  connection: RuntimeConnectionGeneration | null;
}

export const WORKSPACE_FOLDERS_KEY = "folders";

export const WORKSPACE_CHECKOUT_KEY = "workspaceCheckout";

export const WORKSPACE_FILES_CHANGED_KEY = "files-changed";

export const WORKSPACE_LIST_FILES_KEY = "list-files";

export const WORKSPACE_READ_FILE_KEY = "read-file";

export function refreshWorkspaceFileRead(path: string): Promise<void> {
  return replaceCachedRead({ queryKey: [WORKSPACE_READ_FILE_KEY, { path }] });
}

export const useWorkspaceFolders =
  createRuntimeCatalogQuery<WorkspaceFolderSummary[]>(WORKSPACE_FOLDERS_KEY);

export const useWorkspaceCheckout = createParameterizedDataQuery<
  WorkspaceCheckoutQuery,
  Checkout | null
>(WORKSPACE_CHECKOUT_KEY, { staleTime: 0 });

const useChangeList = createParameterizedDataQuery<WorkspaceFileChangesQuery, FileChange[]>(
  WORKSPACE_FILES_CHANGED_KEY,
);

export function useWorkspaceFileChanges(workspaceId: string | undefined) {
  const gitEnabled = useRuntimeCapability("git");
  const { data } = useChangeList(gitEnabled && workspaceId ? { workspaceId } : undefined);
  return useMemo(
    () => data && Object.freeze(data.map((change) => Object.freeze({ ...change }))),
    [data],
  );
}

export function refreshWorkspaceFileChanges(workspaceId: string): Promise<void> {
  return replaceCachedRead({
    queryKey: [WORKSPACE_FILES_CHANGED_KEY, { workspaceId }],
    exact: true,
  });
}

export const useWorkspaceListFiles = createParameterizedDataQuery<
  WorkspaceListFilesQuery,
  WorkspaceFilePage
>(WORKSPACE_LIST_FILES_KEY);

export const useWorkspaceReadFile = createParameterizedDataQuery<
  WorkspaceReadFileQuery,
  WorkspaceFileRead
>(WORKSPACE_READ_FILE_KEY, {
  staleTime: 0,
  keepWhenContinuous: (previous, next) =>
    previous.workspaceId === next.workspaceId && previous.path === next.path,
});

export function useCachedWorkspaceReadFile(params: WorkspaceReadFileQuery | undefined) {
  return useCachedParameterizedData<WorkspaceReadFileQuery, WorkspaceFileRead>(
    WORKSPACE_READ_FILE_KEY,
    params,
  );
}

export const useWorkspaceDirectory = createPagedDataQuery<
  WorkspaceListFilesQuery,
  WorkspaceFilePage
>(WORKSPACE_LIST_FILES_KEY);
