import { compareRuntimeInstants } from "@flame/runtime-client";
import { replaceEqualDeep } from "@tanstack/react-query";
import {
  isBlankSession,
  coversRun,
  isSessionHidden,
  unreadChildFailures,
  type AgentSessionSummary,
  type ChildFailureReads,
  type HiddenSessions,
  type RunOutcomeReads,
} from "@/features/agent/public/session";
import type { WorkspaceFolderSummary } from "@/features/workspace/public/queries";
import type { ProjectSummary } from "@/features/projects/public/projects";
import type {
  WorkGroup,
  WorkIndexContent,
  WorkProjectGroup,
  WorkSession,
} from "@/features/navigation/domain/workIndex";
interface BuildWorkIndexInput {
  folders: readonly WorkspaceFolderSummary[] | undefined;
  projects: readonly ProjectSummary[] | undefined;
  /** Undefined when they could not be read. */
  sessions: readonly AgentSessionSummary[] | undefined;
  /** Listed even while blank: the one on the page, and those holding something unsent. */
  keptSessions: ReadonlySet<string>;
  hiddenSessions: HiddenSessions;
  readOutcomes: RunOutcomeReads;
  childFailureReads: ChildFailureReads;
  pendingReviews: ReadonlyMap<string, number>;
}

function pinnedFirst(a: WorkSession, b: WorkSession): number {
  return Number(b.preferences.favorite) - Number(a.preferences.favorite);
}

function toWorkSession(
  session: AgentSessionSummary,
  readOutcomes: RunOutcomeReads,
  childFailureReads: ChildFailureReads,
  pendingReviews: number | undefined,
): WorkSession {
  const outcome = session.lastRootOutcome;
  const unread =
    readOutcomes &&
    outcome &&
    outcome.type !== "canceled" &&
    !coversRun(readOutcomes[session.id], outcome.ordinal);
  const childFailures = unreadChildFailures(session, childFailureReads);
  return {
    id: session.id,
    version: session.version,
    historyId: session.historyId,
    isolated: session.isolated,
    lastRootId: session.lastRootId,
    title: session.title,
    status: session.status,
    lastRootOutcome: outcome,
    ...(unread && {
      unreadOutcome: {
        runId: outcome.runId,
        kind: outcome.type === "completed" ? "result" : "failure",
      },
    }),
    ...(childFailures.length > 0 && { childFailures }),
    ...(pendingReviews && { pendingReviews }),
    preferences: session.preferences,
    ...(session.projectId ? { projectId: session.projectId } : {}),
    workspaceId: session.workspace.id,
    workspace: session.workspace,
    time: session.time,
  };
}

export function buildWorkIndex({
  folders,
  projects,
  sessions,
  keptSessions,
  hiddenSessions,
  readOutcomes,
  childFailureReads,
  pendingReviews,
}: BuildWorkIndexInput): WorkIndexContent {
  const projectNames = new Map(projects?.map(({ id, name }) => [id, name]));
  const worktreeNames = new Map(
    folders?.filter(({ kind }) => kind === "task").map(({ id, name }) => [id, name]),
  );
  const catalog = (sessions ?? [])
    .map((session) => ({
      ...toWorkSession(session, readOutcomes, childFailureReads, pendingReviews.get(session.id)),
      projectName: session.projectId ? projectNames.get(session.projectId) : undefined,
      worktreeName: session.workspace.id ? worktreeNames.get(session.workspace.id) : undefined,
    }))
    .sort((a, b) => compareRuntimeInstants(b.time, a.time));
  const byProject = new Map<string, WorkSession[]>();
  const byDirectory = new Map<string, WorkSession[]>();
  const recents: WorkSession[] = [];
  const hidden: WorkSession[] = [];
  const indexedDirectories = new Set<string>();
  for (const session of catalog) {
    if (!session.projectId && session.workspaceId) indexedDirectories.add(session.workspaceId);
    if (isBlankSession(session) && !keptSessions.has(session.id)) continue;
    if (isSessionHidden(session, hiddenSessions)) {
      hidden.push(session);
      continue;
    }
    recents.push(session);
    if (session.projectId) {
      const members = byProject.get(session.projectId);
      if (members) {
        members.push(session);
      } else {
        byProject.set(session.projectId, [session]);
      }
      continue;
    }
    const key = session.workspaceId;
    if (!key) continue;
    const directory = byDirectory.get(key);
    if (directory) {
      directory.push(session);
    } else {
      byDirectory.set(key, [session]);
    }
  }

  // A folder whose Sessions all joined Projects has nothing left to show here.
  const groups: WorkGroup[] | undefined = folders?.flatMap((folder) => {
    const owned = byDirectory.get(folder.id) ?? [];
    if (sessions && !indexedDirectories.has(folder.id) && folder.sessionCount > 0) return [];
    return [{ folder, sessions: owned.sort(pinnedFirst) }];
  });

  const projectGroups: WorkProjectGroup[] | undefined = projects?.map((project) => ({
    project,
    sessions: (byProject.get(project.id) ?? []).sort(pinnedFirst),
  }));

  return { groups, projects: projectGroups, recents, hidden };
}

/** Every row whose session is another object is drawn anew, so one that has not changed stays the same. */
export function shareUnchanged(
  previous: WorkIndexContent,
  next: WorkIndexContent,
): WorkIndexContent {
  const known = new Map(
    [...previous.recents, ...previous.hidden].map((session) => [session.id, session]),
  );
  const kept = new Map(
    [...next.recents, ...next.hidden].map((session) => [
      session,
      replaceEqualDeep(known.get(session.id), session),
    ]),
  );
  const share = (sessions: WorkSession[]) =>
    sessions.map((session) => kept.get(session) ?? session);
  return {
    groups: next.groups?.map((group) => ({ ...group, sessions: share(group.sessions) })),
    projects: next.projects?.map((group) => ({ ...group, sessions: share(group.sessions) })),
    recents: share(next.recents),
    hidden: share(next.hidden),
  };
}
