import type { FlameClient } from "./sdk";
import type { Workspace, TaskTree } from "./generated/wire.generated";

export async function getWorkspace(
  client: { workspaces: Pick<FlameClient["workspaces"], "list"> },
  workspaceId: string,
  signal?: AbortSignal,
): Promise<Workspace> {
  const { items } = await client.workspaces.list({ workspaceId }, signal);
  const value = items[0];
  if (items.length !== 1 || value?.id !== workspaceId) throw new Error("Workspace is unavailable");
  return value;
}

type TaskClient = {
  workspaces: Pick<FlameClient["workspaces"], "list" | "resolve">;
  tasks: Pick<FlameClient["tasks"], "list">;
};

export interface TaskListing {
  current?: Workspace;
  sources: Workspace[];
  items: { task: TaskTree; location?: Workspace; source: Workspace }[];
}

async function currentRepository(
  client: TaskClient,
  workspaceId: string,
  signal?: AbortSignal,
): Promise<Workspace | undefined> {
  const workspace = await getWorkspace(client, workspaceId, signal);
  const root =
    workspace.repositoryId && workspace.repositoryId !== workspace.id
      ? await client.workspaces.resolve({ kind: "repository", rootId: workspaceId }, signal)
      : workspace;
  if (root.kind !== "task") return root.repositoryId ? root : undefined;

  const { items, sources } = await client.tasks.list({ workspaceId: root.id }, signal);
  const source = sources.find(({ id }) => id === items[0]?.sourceId);
  if (!source) throw new Error("Task workspace has no registered source");
  return source;
}

export async function readTaskCatalog(
  client: TaskClient,
  { workspaceId, filter }: { workspaceId: string; filter?: "all" | { sourceId: string } },
  signal?: AbortSignal,
): Promise<TaskListing> {
  const current = await currentRepository(client, workspaceId, signal);
  const query =
    filter === "all" ? {} : (filter ?? (current ? { sourceId: current.id } : { workspaceId }));
  const catalog = client.tasks.list(query, signal);
  const sources = new Map((await catalog).sources.map((value) => [value.id, value]));
  if (current) sources.set(current.id, current);
  // A selected checkout can outlive its last active task.
  if (typeof filter === "object" && !sources.has(filter.sourceId)) {
    const selected = await getWorkspace(client, filter.sourceId, signal);
    if (selected.repositoryId === selected.id) sources.set(selected.id, selected);
  }
  const items: TaskListing["items"] = [];
  for await (const task of catalog) {
    const source = sources.get(task.sourceId);
    if (!source) throw new Error("Task source is unavailable");
    const location =
      task.workspaceId && task.available
        ? await getWorkspace(client, task.workspaceId, signal)
        : undefined;
    items.push({ task, location, source });
  }
  return {
    current,
    sources: Array.from(sources.values()),
    items,
  };
}
