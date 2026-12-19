import { useMemo } from "react";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { type FileEntryType } from "@/foundation/protocolValues.generated";
import {
  type FileContent,
  type WorkspaceCheckout,
  type WorkspaceFileChange,
} from "@flame/runtime-client/wire";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { replaceCachedRead } from "@/lib/queryClient";
import {
  createDataQuery,
  createPagedDataQuery,
  createParameterizedDataQuery,
  useCachedParameterizedData,
} from "@/extensions/dataQuery";
export interface WorkspaceFolderSummary {
  id: string;
  name: string;
  sessionCount: number;
  cwdMissing?: boolean;
}

export interface WorkspaceCheckoutQuery {
  path: string;
  connection: RuntimeConnectionGeneration;
}

export interface WorkspaceFileChangesQuery {
  cwd: string;
}

export interface WorkspaceListFilesQuery {
  cwd?: string;
  path?: string;
  recursive?: boolean;
  nameQuery?: string;
  limit?: number;
  cursor?: string;
}

export interface WorkspaceFileEntry {
  path: string;
  name: string;
  type: FileEntryType;
  sizeBytes?: number;
}

export interface WorkspaceFilePage {
  data: WorkspaceFileEntry[];
  nextCursor?: string;
  coverage: { scannedEntries: number; excludedEntries: number; budgetExhausted: boolean };
}

export interface WorkspaceReadFileQuery {
  path: string;
  cwd?: string;
  startLine?: number;
  endLine?: number;
  fromEnd?: boolean;
}

export interface WorkspaceFileContent extends FileContent {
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

export const useWorkspaceFolders = createDataQuery<WorkspaceFolderSummary[]>(WORKSPACE_FOLDERS_KEY);

export const useWorkspaceCheckout = createParameterizedDataQuery<
  WorkspaceCheckoutQuery,
  WorkspaceCheckout | null
>(WORKSPACE_CHECKOUT_KEY, { staleTime: 0 });

const useChangeList = createParameterizedDataQuery<
  WorkspaceFileChangesQuery,
  WorkspaceFileChange[]
>(WORKSPACE_FILES_CHANGED_KEY);

export function useWorkspaceFileChanges(cwd: string | undefined) {
  const gitEnabled = useRuntimeCapability("git");
  const { data } = useChangeList(gitEnabled && cwd ? { cwd } : undefined);
  return useMemo(
    () => data && Object.freeze(data.map((change) => Object.freeze({ ...change }))),
    [data],
  );
}

export function refreshWorkspaceFileChanges(cwd: string): Promise<void> {
  return replaceCachedRead({ queryKey: [WORKSPACE_FILES_CHANGED_KEY, { cwd }], exact: true });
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
  keepWhenContinuous: (previous, next) => previous.cwd === next.cwd && previous.path === next.path,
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
