import { useMemo } from "react";
import { useDebouncedValue } from "@tanstack/react-pacer";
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
  /** Reads from this line on, as far as one read goes. */
  startLine?: number;
}

export interface WorkspaceFileContent {
  source: import("@flame/component-sdk").CapturedFile["source"];
  version: FileQuote;
  content: string;
  startLine: number;
  endLine: number;
  moreAfter: boolean;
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

const useFileMatches = createParameterizedDataQuery<WorkspaceListFilesQuery, WorkspaceFilePage>(
  WORKSPACE_LIST_FILES_KEY,
  { keepsLast: (last, next) => last.workspaceId === next.workspaceId },
);

/**
 * Finds files by the words of their path, the best match first. Without a query there is
 * nothing to find. The last answer stays, as far as it fits, until the next one is here.
 */
export function useWorkspaceFileSearch(
  workspaceId: string | undefined,
  query: string | undefined,
  limit: number,
) {
  const [settled] = useDebouncedValue(query, { wait: 120, leading: true });
  const { data, error, isPlaceholderData, refetch } = useFileMatches(
    workspaceId && query !== undefined && settled !== undefined
      ? { workspaceId, recursive: true, nameQuery: settled, limit }
      : undefined,
  );
  const answered = settled === query && !isPlaceholderData;
  const entries = useMemo(() => {
    if (answered || query === undefined) return data?.items;
    const words = query.toLowerCase().split(/\s+/);
    return data?.items.filter(({ path }) => {
      const text = path.toLowerCase();
      return words.every((word) => text.includes(word));
    });
  }, [data, answered, query]);
  return {
    entries,
    error: answered ? error : null,
    isPending: query !== undefined && !(answered && (data || error)),
    refetch,
  };
}

export const useWorkspaceReadFile = createParameterizedDataQuery<
  WorkspaceReadFileQuery,
  WorkspaceFileContent
>(WORKSPACE_READ_FILE_KEY, { staleTime: 0 });

export const useWorkspaceDirectory = createPagedDataQuery<
  WorkspaceListFilesQuery,
  WorkspaceFilePage
>(WORKSPACE_LIST_FILES_KEY);
