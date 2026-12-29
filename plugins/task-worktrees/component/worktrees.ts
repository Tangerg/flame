import type {
  Translate,
  WorkspaceComponentContext,
} from "@flame/component-sdk";
import {
  compareRuntimeInstants,
  readTaskCatalog,
  mutationSettlementIsUnknown,
  type TaskListing,
} from "@flame/runtime-client";
import type { Session, TaskTree } from "@flame/runtime-client/wire";
import type { Tone } from "@flame/ui";
import { distinctIdPrefixes } from "@flame/ui/workspace-labels";

export type WorktreeContext = WorkspaceComponentContext<
  "repositories" | "tasks" | "taskSessions"
>;

type Listed = TaskListing["items"][number];

export interface Worktree extends Listed {
  readonly code: string;
  readonly session?: Session;
  readonly sessionIssue?: { error?: unknown };
  readonly repeated?: boolean;
}

export interface WorktreeCatalog extends Omit<TaskListing, "items"> {
  readonly items: readonly Worktree[];
}

export function usedAt({
  task,
  session,
  location,
}: Worktree): string | undefined {
  return session?.lastActivityAt ?? location?.lastActiveAt ?? task.updatedAt;
}

async function latestSession(
  sessions: WorktreeContext["runtime"]["sessions"],
  { id: workspaceId, lastActiveAt }: NonNullable<Listed["location"]>,
  signal: AbortSignal,
) {
  const first = (await sessions.list({ workspaceId, limit: 1 }, signal))
    .items[0];
  if (
    !first?.preferences.favorite ||
    !lastActiveAt ||
    compareRuntimeInstants(first.session.lastActivityAt, lastActiveAt) >= 0
  ) {
    return first?.session;
  }

  const recent = (
    await sessions.list({ workspaceId, favorite: false, limit: 1 }, signal)
  ).items[0];
  return recent &&
    compareRuntimeInstants(
      recent.session.lastActivityAt,
      first.session.lastActivityAt,
    ) > 0
    ? recent.session
    : first.session;
}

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
  const codes = distinctIdPrefixes(items.map(({ task }) => task.id));
  const worktrees = await Promise.all(
    items.map(async (item): Promise<Worktree> => {
      const tree = { ...item, code: codes.get(item.task.id)! };
      if (!item.location?.sessionCount || item.location.state !== "ready") {
        return tree;
      }
      try {
        const session = await latestSession(
          runtime.sessions,
          item.location,
          signal,
        );
        return session ? { ...tree, session } : { ...tree, sessionIssue: {} };
      } catch (error) {
        signal.throwIfAborted();
        return { ...tree, sessionIssue: { error } };
      }
    }),
  );
  const byTitle = Map.groupBy(
    worktrees.filter(
      ({ location, sessionIssue }) =>
        location?.state === "ready" && !sessionIssue,
    ),
    ({ session }) => (session ? session.title || "" : undefined),
  );
  const repeated = new Set(
    [...byTitle.values()].filter((group) => group.length > 1).flat(),
  );
  return {
    ...repositories,
    items: worktrees
      .sort((left, right) => {
        const a = usedAt(left);
        const b = usedAt(right);
        return a && b
          ? compareRuntimeInstants(b, a)
          : Number(!!b) - Number(!!a);
      })
      .map((tree) => (repeated.has(tree) ? { ...tree, repeated: true } : tree)),
  };
}

type Sessions = WorktreeContext["runtime"]["sessions"];
type Start = ReturnType<Sessions["create"]>;

export type TaskSessionResult =
  | { state: "ready"; session: Session }
  | { state: "changed" }
  | { state: "unknown"; command: Start; error: unknown };

export async function startOrResumeSession(
  sessions: Sessions,
  {
    workspaceId,
    displayed,
    projectId,
    retry,
  }: {
    workspaceId: string;
    displayed?: Session;
    projectId?: string;
    retry?: Start;
  },
  signal: AbortSignal,
): Promise<TaskSessionResult> {
  signal.throwIfAborted();
  if (displayed && !retry) return { state: "ready", session: displayed };
  if (!retry) {
    const first = await sessions.list({ workspaceId, limit: 1 }, signal);
    if (first.items.length) return { state: "changed" };
  }
  signal.throwIfAborted();
  let command: Start | undefined;
  try {
    command = retry
      ? retry.retry({ signal })
      : sessions.create({ workspaceId, projectId }, signal);
    return { state: "ready", session: (await command).card.session };
  } catch (error) {
    if (command && mutationSettlementIsUnknown(error)) {
      return { state: "unknown", command, error };
    }
    if (!command && retry) return { state: "unknown", command: retry, error };
    throw error;
  }
}

export function worktreeName(
  { code, location, session, sessionIssue }: Worktree,
  t: Translate,
): string {
  if (session) return session.title || t("common.untitledSession");
  return location?.state === "ready" && !sessionIssue
    ? t("unused")
    : t("unnamed", { id: code });
}

export function worktreeTitle(tree: Worktree, t: Translate): string {
  const name = worktreeName(tree, t);
  return tree.repeated ? `${t("unnamed", { id: tree.code })} · ${name}` : name;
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
  missing: "warning",
  setupFailed: "warning",
};
