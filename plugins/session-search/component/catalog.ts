import { createSessionSearchCatalog } from "@flame/component-sdk/session-search";
import type { SessionCard, Workspace } from "@flame/runtime-client";

export function sessionSearchCatalog(
  cards: readonly SessionCard[],
  workspaces: readonly Workspace[],
  untitled: string,
) {
  const paths = new Map(workspaces.map(({ id, root }) => [id, root.hostPath]));
  return createSessionSearchCatalog(
    cards.map(({ session: { id, title, workspaceId, lastActivityAt } }) => ({
      id,
      title: title.trim() ? title : untitled,
      path: paths.get(workspaceId ?? "") ?? "",
      time: lastActivityAt,
    })),
  );
}
