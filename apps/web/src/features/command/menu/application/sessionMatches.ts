import { createSessionSearchCatalog } from "@flame/component-sdk/session-search";
import { sessionDisplayTitle, type AgentSessionSummary } from "@/features/agent/public/session";
import type { ProjectSummary } from "@/features/projects/public/projects";
import type { Translate } from "@/lib/i18n/index";

export function workbenchSessionCatalog(
  sessions: readonly AgentSessionSummary[],
  projects: readonly ProjectSummary[],
  t: Translate,
) {
  const names = new Map(projects.map(({ id, name }) => [id, name]));
  return createSessionSearchCatalog(
    sessions.map(({ id, workspace, projectId, title, time }) => ({
      id,
      title: sessionDisplayTitle(t, title),
      path: workspace.path,
      worktree: workspace.kind === "task",
      projectId,
      project: projectId ? names.get(projectId) : undefined,
      time,
    })),
    (id) => t("folder.worktree", { id }),
  );
}
