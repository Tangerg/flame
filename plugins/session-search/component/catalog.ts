import { createSessionSearchCatalog } from "@flame/component-sdk/session-search";
import type { SessionCard, Workspace } from "@flame/runtime-client";

export function sessionSearchCatalog(
  cards: readonly SessionCard[],
  workspaces: readonly Workspace[],
  untitled: string,
  worktreeLabel: (id: string) => string,
) {
  const folders = new Map(workspaces.map((folder) => [folder.id, folder]));
  return createSessionSearchCatalog(
    cards.map(({ session: { id, title, workspaceId, lastActivityAt } }) => {
      const folder = workspaceId ? folders.get(workspaceId) : undefined;
      return {
        id,
        title: title.trim() ? title : untitled,
        path: folder?.root.hostPath ?? "",
        worktree: folder?.kind === "task",
        time: lastActivityAt,
      };
    }),
    worktreeLabel,
  );
}
