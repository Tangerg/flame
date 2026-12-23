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
  workspaces: Pick<FlameClient["workspaces"], "list">;
  tasks: Pick<FlameClient["tasks"], "list">;
};

export interface TaskListing {
  current?: Workspace;
  sources: Workspace[];
  items: { task: TaskTree; location?: Workspace; source: Workspace }[];
}

export async function readTaskCatalog(
  client: TaskClient,
  scope: { workspaceId: string } | { sourceId?: string },
  signal?: AbortSignal,
): Promise<TaskListing> {
  let current: Workspace | undefined;
  let sourceId: string | undefined;
  if ("workspaceId" in scope) {
    const workspace = await getWorkspace(client, scope.workspaceId, signal);
    if (workspace.kind === "task") {
      const task = (await client.tasks.list({ workspaceId: workspace.id }, signal)).items[0];
      if (!task) throw new Error("Task workspace has no registered source");
      sourceId = task.sourceId;
    } else {
      sourceId = workspace.repositoryId ?? workspace.id;
      if (workspace.repositoryId === workspace.id) current = workspace;
    }
  } else sourceId = scope.sourceId;
  const catalog = client.tasks.list({ sourceId }, signal);
  const sources = new Map((await catalog).sources.map((value) => [value.id, value]));
  if (current) sources.set(current.id, current);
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
    current: sourceId ? sources.get(sourceId) : undefined,
    sources: Array.from(sources.values()),
    items,
  };
}
