import { compareRuntimeInstants } from "@flame/runtime-client";
import { workspaceLabels } from "@flame/ui/workspace-labels";

interface SessionSearchEntry {
  id: string;
  title: string;
  path: string;
  time: string;
  projectId?: string;
  project?: string;
}

const MATCH_LIMIT = 20;

export function createSessionSearchCatalog(
  entries: readonly SessionSearchEntry[],
) {
  const labels = workspaceLabels(entries.map(({ path }) => path));
  const occurrences = new Map<string, number>();
  const rows = entries.map((entry) => {
    const name = JSON.stringify([entry.projectId, entry.path, entry.title]);
    occurrences.set(name, (occurrences.get(name) ?? 0) + 1);
    return {
      entry: { ...entry },
      name,
      title: entry.title.toLowerCase(),
      project: entry.project?.toLowerCase() ?? "",
      path: entry.path.replaceAll("\\", "/").toLowerCase(),
    };
  });
  rows.sort((a, b) => compareRuntimeInstants(b.entry.time, a.entry.time));

  function result({ entry, name }: (typeof rows)[number]) {
    return {
      ...entry,
      workspace: labels.get(entry.path)!,
      repeatedTitle: occurrences.get(name)! > 1,
    };
  }

  return {
    matches(query: string, recentLimit = MATCH_LIMIT) {
      const needle = query.trim().toLowerCase();
      if (!needle)
        return rows
          .slice(0, Math.max(0, Math.min(recentLimit, MATCH_LIMIT)))
          .map(result);
      const terms = needle
        .split(/\s+/u)
        .map((text) => ({ text, path: text.replaceAll("\\", "/") }));
      const titles: typeof rows = [];
      const related: typeof rows = [];
      for (const row of rows) {
        if (terms.every(({ text }) => row.title.includes(text))) {
          titles.push(row);
          if (titles.length === MATCH_LIMIT) break;
        } else if (
          related.length < MATCH_LIMIT &&
          terms.every(
            ({ text, path }) =>
              row.title.includes(text) ||
              row.project.includes(text) ||
              row.path.includes(path),
          )
        ) {
          related.push(row);
        }
      }
      return titles
        .concat(related.slice(0, MATCH_LIMIT - titles.length))
        .map(result);
    },
  };
}
