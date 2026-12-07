import type {
  WorkspaceFileEntry,
  WorkspaceFilePage,
} from "@/features/workspace/application/workspaceQueries";
export function visualFilePage(entries: readonly WorkspaceFileEntry[]): WorkspaceFilePage {
  return {
    data: [...entries],
    coverage: { scannedEntries: entries.length, excludedEntries: 0, budgetExhausted: false },
  };
}
