import { compareRuntimeInstants, type Session } from "@flame/runtime-client";
import { workspaceLabels } from "@flame/ui/workspace-labels";

const maximumMatches = 20;

export function sessionSearchCatalog(sessions: readonly Session[], untitled: string) {
  const seenNames = new Set<string>();
  const repeatedNames = new Set<string>();
  const rows = sessions.map((session) => {
    const title = session.title.trim() ? session.title : untitled;
    const path = session.workspace.ref.path;
    const nameKey = JSON.stringify([path, title]);
    if (seenNames.has(nameKey)) repeatedNames.add(nameKey);
    else seenNames.add(nameKey);
    return {
      id: session.id,
      title,
      path,
      nameKey,
      time: session.updatedAt,
      searchableTitle: title.toLowerCase(),
      searchablePath: path.replaceAll("\\", "/").toLowerCase(),
    };
  });
  rows.sort((a, b) => compareRuntimeInstants(b.time, a.time));
  return {
    repeatedNames,
    workspaces: workspaceLabels(rows.map(({ path }) => path)),
    matches(query: string) {
      const terms = query
        .trim()
        .toLowerCase()
        .split(/\s+/u)
        .map((term) => ({ title: term, path: term.replaceAll("\\", "/") }));
      const titleMatches: typeof rows = [];
      const otherMatches: typeof rows = [];
      for (const row of rows) {
        if (terms.every((term) => row.searchableTitle.includes(term.title))) {
          titleMatches.push(row);
          if (titleMatches.length === maximumMatches) break;
        } else if (
          otherMatches.length < maximumMatches &&
          terms.every((term) =>
            row.searchableTitle.includes(term.title) || row.searchablePath.includes(term.path)
          )
        ) {
          otherMatches.push(row);
        }
      }
      return titleMatches.concat(otherMatches.slice(0, maximumMatches - titleMatches.length));
    },
  };
}
