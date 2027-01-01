import { compareRuntimeInstants } from "@flame/runtime-client";
import {
  distinctIdPrefixes,
  distinctPathSuffixes,
} from "@flame/ui/distinct-names";

interface SessionSearchEntry {
  id: string;
  title: string;
  path: string;
  worktree: boolean;
  time: string;
  projectId?: string;
  project?: string;
}

export function createSessionSearchCatalog(
  entries: readonly SessionSearchEntry[],
  worktreeLabel: (id: string) => string,
) {
  const tasks = new Map<string, string>();
  for (const { worktree, path } of entries) {
    if (worktree && path && !tasks.has(path)) {
      tasks.set(path, distinctPathSuffixes([path]).get(path)!);
    }
  }
  const codes = distinctIdPrefixes(tasks.values());
  const labels = distinctPathSuffixes(
    entries.filter(({ worktree }) => !worktree).map(({ path }) => path),
  );
  const occurrences = new Map<string, number>();
  const rows = entries.map((entry) => {
    const task = tasks.get(entry.path);
    const workspace =
      task && entry.worktree
        ? worktreeLabel(codes.get(task)!)
        : (labels.get(entry.path) ?? "");
    const name = JSON.stringify([entry.projectId, entry.path, entry.title]);
    occurrences.set(name, (occurrences.get(name) ?? 0) + 1);
    return {
      entry: { ...entry, workspace },
      name,
      title: entry.title.toLowerCase(),
      project: entry.project?.toLowerCase() ?? "",
      path: entry.path.replaceAll("\\", "/").toLowerCase(),
      workspace: workspace.toLowerCase(),
    };
  });
  rows.sort((a, b) => compareRuntimeInstants(b.entry.time, a.entry.time));

  function result({ entry, name }: (typeof rows)[number]) {
    return {
      ...entry,
      repeatedTitle: occurrences.get(name)! > 1,
    };
  }

  return {
    matches(query: string, limit = 20) {
      if (limit <= 0) return [];
      const needle = query.trim().toLowerCase();
      if (!needle) return rows.slice(0, limit).map(result);
      const terms = needle
        .split(/\s+/u)
        .map((text) => ({ text, path: text.replaceAll("\\", "/") }));
      const titles: typeof rows = [];
      const related: typeof rows = [];
      for (const row of rows) {
        if (terms.every(({ text }) => row.title.includes(text))) {
          titles.push(row);
          if (titles.length === limit) break;
        } else if (
          related.length < limit &&
          terms.every(
            ({ text, path }) =>
              row.title.includes(text) ||
              row.project.includes(text) ||
              row.workspace.includes(text) ||
              row.path.includes(path),
          )
        ) {
          related.push(row);
        }
      }
      return titles.concat(related.slice(0, limit - titles.length)).map(result);
    },
  };
}
