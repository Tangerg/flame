import { compareRuntimeInstants } from "@flame/runtime-client";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { sessionDisplayTitle, type AgentSessionSummary } from "@/features/agent/public/session";
import { type ProjectSummary } from "@/features/projects/public/projects";
import { type Translate } from "@/lib/i18n/index";

const RECENT_LIMIT = 5;
const MATCH_LIMIT = 20;

export function sessionSearchRows(
  sessions: readonly AgentSessionSummary[],
  projects: readonly ProjectSummary[],
  t: Translate,
) {
  const names = new Map(projects.map((project) => [project.id, project.name]));
  const labels = workspaceLabels(sessions.map((session) => session.workspace.path));
  const occurrences = new Map<string, number>();
  const rows = sessions.map(({ id, workspace, projectId, title: raw, time }) => {
    const title = sessionDisplayTitle(t, raw);
    const project = projectId ? names.get(projectId) : undefined;
    const path = workspace.path;
    const identity = JSON.stringify([projectId, path, title]);
    occurrences.set(identity, (occurrences.get(identity) ?? 0) + 1);
    return {
      id,
      title,
      projectId,
      project,
      path,
      workspace: labels.get(path) ?? path,
      time,
      identity,
      titleSearch: title.toLowerCase(),
      projectSearch: project?.toLowerCase() ?? "",
      pathSearch: path.replaceAll("\\", "/").toLowerCase(),
    };
  });
  return rows
    .sort((left, right) => compareRuntimeInstants(right.time, left.time))
    .map((row) => ({ ...row, repeatedTitle: (occurrences.get(row.identity) ?? 0) > 1 }));
}

type SessionSearchRow = ReturnType<typeof sessionSearchRows>[number];

export function matchSessions(rows: readonly SessionSearchRow[], query: string) {
  const needle = query.trim().toLowerCase();
  if (!needle) return rows.slice(0, RECENT_LIMIT);
  const terms = needle.split(/\s+/u).map((term) => ({
    text: term,
    path: term.replaceAll("\\", "/"),
  }));
  const titleMatches: SessionSearchRow[] = [];
  const relatedMatches: SessionSearchRow[] = [];
  for (const row of rows) {
    if (terms.every(({ text }) => row.titleSearch.includes(text))) {
      titleMatches.push(row);
      if (titleMatches.length === MATCH_LIMIT) return titleMatches;
    } else if (
      relatedMatches.length < MATCH_LIMIT &&
      terms.every(
        ({ text, path }) =>
          row.titleSearch.includes(text) ||
          row.projectSearch.includes(text) ||
          row.pathSearch.includes(path),
      )
    ) {
      relatedMatches.push(row);
    }
  }
  return [...titleMatches, ...relatedMatches.slice(0, MATCH_LIMIT - titleMatches.length)];
}
