import type { TopicName } from "@flame/runtime-client/wire";

export type WorkspaceInvalidationTarget =
  | "agentSessionProjection"
  | "approvalMode"
  | "approvalRules"
  | "checkout"
  | "fileList"
  | "fileRead"
  | "filesChanged"
  | "folders"
  | "models"
  | "pendingRunInputs"
  | "projects"
  | "providers"
  | "sessionApprovalMode"
  | "sessionShells"
  | "sessions";

export interface WorkspaceInvalidationEvent {
  topics: readonly TopicName[];
  sessionIds?: string[];
  paths?: string[];
  workspaceIds?: string[];
}

interface WorkspaceQueryScope {
  sessionId?: string;
  workspaceId?: string;
  cwd?: string;
  path?: string;
}

const FILE_TARGETS = new Set<WorkspaceInvalidationTarget>([
  "checkout",
  "filesChanged",
  "fileList",
  "fileRead",
]);

export function workspaceQueryAffected(
  target: WorkspaceInvalidationTarget,
  params: WorkspaceQueryScope | undefined,
  event: WorkspaceInvalidationEvent,
): boolean {
  if (target === "sessionShells") {
    return (
      !event.sessionIds?.length || !params?.sessionId || event.sessionIds.includes(params.sessionId)
    );
  }
  if (!FILE_TARGETS.has(target)) return true;
  if (!event.topics.includes("workspace")) return true;
  if (
    event.workspaceIds?.length &&
    params?.workspaceId &&
    !event.workspaceIds.includes(params.workspaceId)
  ) {
    return false;
  }
  if (target !== "fileRead" && target !== "fileList") return true;
  return pathInScope(target, params?.path, params?.cwd, event);
}

// A read is affected by changes at or below its path; a listing also by its ancestors.
function pathInScope(
  target: "fileRead" | "fileList",
  queryPath: string | undefined,
  root: string | undefined,
  event: WorkspaceInvalidationEvent,
): boolean {
  if (!event.paths?.length) return true;
  const query = relativePath(queryPath ?? ".", root);
  const paths = event.paths.map((path) => relativePath(path, root));
  if (query === undefined || paths.includes(undefined)) return true;
  return paths.some(
    (path) =>
      path !== undefined &&
      (atOrBelow(query, path) || (target === "fileList" && atOrBelow(path, query))),
  );
}

function relativePath(path: string, root?: string): string | undefined {
  if (root && path.startsWith(`${root}/`)) path = path.slice(root.length + 1);
  if (path.startsWith("/") || path.split("/").includes("..")) return undefined;
  return (
    path
      .split("/")
      .filter((part) => part && part !== ".")
      .join("/") || "."
  );
}

function atOrBelow(path: string, parent: string): boolean {
  return parent === "." || path === parent || path.startsWith(`${parent}/`);
}

const TOPIC_INVALIDATIONS = {
  workspace: ["checkout", "filesChanged", "fileList", "fileRead"],
  workspaces: ["folders"],
  // Comes with every change of its runs and requests too, which name their Run alone.
  sessions: ["sessions", "agentSessionProjection"],
  requests: ["pendingRunInputs"],
  runs: [],
  settings: ["agentSessionProjection"],
  goals: ["agentSessionProjection"],
  plan: ["agentSessionProjection"],
  models: ["providers", "models"],
  policy: ["approvalMode", "sessionApprovalMode", "approvalRules"],
  projects: ["projects"],
  shells: ["sessionShells"],
  // The installed plugins follow these catalogs themselves.
  plugins: [],
  backends: [],
  bindings: [],
} as const satisfies Partial<Record<TopicName, readonly WorkspaceInvalidationTarget[]>>;

export const workspaceCatalogTopics = (
  Object.keys(TOPIC_INVALIDATIONS) as (keyof typeof TOPIC_INVALIDATIONS)[]
).filter((name) => name !== "workspace");

export function workspaceInvalidations(
  event: WorkspaceInvalidationEvent,
): WorkspaceInvalidationTarget[] {
  const targets = new Set<WorkspaceInvalidationTarget>();
  const table: Partial<Record<TopicName, readonly WorkspaceInvalidationTarget[]>> =
    TOPIC_INVALIDATIONS;
  for (const topic of event.topics) {
    for (const target of table[topic] ?? []) {
      targets.add(target);
    }
  }
  return [...targets];
}
