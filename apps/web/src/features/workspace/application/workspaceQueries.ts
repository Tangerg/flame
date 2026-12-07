import { type FileEntryType } from "@/foundation/protocolValues.generated";
import { type WorkspaceCheckout } from "@flame/runtime-client/wire";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { replaceCachedRead } from "@/lib/queryClient";
import { type FileVersion } from "@/features/workspace/public/fileReference";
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

export interface WorkspaceFileChange {
  path: string;
  change: "add" | "mod" | "del" | "renamed";
  previousPath?: string;
  added?: number;
  removed?: number;
  binary?: boolean;
}

export interface WorkspaceFileChangesQuery {
  cwd?: string;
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

export interface WorkspaceFileContent {
  content: string;
  startLine: number;
  endLine: number;
  totalLines: number;
  truncated?: boolean;
  version?: FileVersion;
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

export const useWorkspaceFileChanges = createParameterizedDataQuery<
  WorkspaceFileChangesQuery,
  WorkspaceFileChange[]
>(WORKSPACE_FILES_CHANGED_KEY);

export function refreshWorkspaceFileChanges(cwd: string): Promise<void> {
  return replaceCachedRead({ queryKey: [WORKSPACE_FILES_CHANGED_KEY, { cwd }], exact: true });
}

export const useWorkspaceListFiles = createParameterizedDataQuery<
  WorkspaceListFilesQuery,
  WorkspaceFilePage
>(WORKSPACE_LIST_FILES_KEY);

export const useWorkspaceReadFile = createParameterizedDataQuery<
  WorkspaceReadFileQuery,
  WorkspaceFileContent
>(WORKSPACE_READ_FILE_KEY, {
  keepWhenContinuous: (previous, next) => previous.cwd === next.cwd && previous.path === next.path,
});

export function useCachedWorkspaceReadFile(params: WorkspaceReadFileQuery | undefined) {
  return useCachedParameterizedData<WorkspaceReadFileQuery, WorkspaceFileContent>(
    WORKSPACE_READ_FILE_KEY,
    params,
  );
}

export const useWorkspaceDirectory = createPagedDataQuery<
  WorkspaceListFilesQuery,
  WorkspaceFilePage
>(WORKSPACE_LIST_FILES_KEY);
