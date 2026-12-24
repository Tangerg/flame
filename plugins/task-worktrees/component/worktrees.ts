import type {
  Translate,
  WorkspaceComponentContext,
} from "@flame/component-sdk";
import { readTaskCatalog, type TaskListing } from "@flame/runtime-client";
import type { Session, TaskTree } from "@flame/runtime-client/wire";
import type { Tone } from "@flame/ui";

export type WorktreeContext = WorkspaceComponentContext<
  "repositories" | "tasks" | "taskSessions"
>;

type Listed = TaskListing["items"][number];

export interface Worktree extends Listed {
  readonly session?: Session;
}

export interface WorktreeCatalog extends Omit<TaskListing, "items"> {
  readonly items: readonly Worktree[];
}

export function usedAt({ task, session }: Worktree): string | undefined {
  return session?.lastActivityAt ?? task.effects[0]?.updatedAt;
}

// A task folder has a random name, so its newest session says what it is for.
// The Runtime lets this panel read the sessions of ready worktrees only.
export async function readWorktrees(
  runtime: WorktreeContext["runtime"],
  scope: Parameters<typeof readTaskCatalog>[1],
  signal: AbortSignal,
): Promise<WorktreeCatalog> {
  const { items, ...repositories } = await readTaskCatalog(
    runtime,
    scope,
    signal,
  );
  const worktrees = await Promise.all(
    items.map(async (item): Promise<Worktree> => {
      if (!item.location?.sessionCount) return item;
      const sessions = await runtime.sessions.list(
        { workspaceId: item.location.id, limit: 1 },
        signal,
      );
      return { ...item, session: sessions.items[0]?.session };
    }),
  );
  const moment = (worktree: Worktree) =>
    Date.parse(usedAt(worktree) ?? "") || 0;
  return {
    ...repositories,
    items: worktrees.sort((left, right) => moment(right) - moment(left)),
  };
}

export function worktreeTitle(
  { task, location, session }: Worktree,
  t: Translate,
): string {
  if (session) return session.title || t("common.untitledSession");
  return location ? t("unused") : t("unnamed", { id: task.id.slice(0, 7) });
}

export function repositoryName({ source }: Worktree): string {
  return source.name || source.root.label;
}

export const shortCommit = ({ task }: Worktree) => task.baseCommit.slice(0, 7);

type Condition = TaskTree["state"] | "missing" | "setupFailed";

export function conditionOf({ state, available, setup }: TaskTree): Condition {
  if (state !== "ready") return state;
  if (!available) return "missing";
  return setup && setup.exitCode !== 0 ? "setupFailed" : "ready";
}

export const CONDITION_TONE: Partial<Record<Condition, Tone>> = {
  failed: "danger",
  missing: "warning",
  needsReconciliation: "warning",
  setupFailed: "warning",
};
