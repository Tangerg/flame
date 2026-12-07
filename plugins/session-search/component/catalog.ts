import { createSessionSearchCatalog } from "@flame/component-sdk/session-search";
import type { Session } from "@flame/runtime-client";

export function sessionSearchCatalog(sessions: readonly Session[], untitled: string) {
  return createSessionSearchCatalog(
    sessions.map(({ id, title, workspace, updatedAt }) => ({
      id,
      title: title.trim() ? title : untitled,
      path: workspace.ref.path,
      time: updatedAt,
    })),
  );
}
