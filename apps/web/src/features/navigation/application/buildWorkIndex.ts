import {
  isRunOutcomeRead,
  unreadChildFailures,
  type AgentSessionSummary,
  type ChildFailureReads,
  type RunOutcomeReads,
} from "@/features/agent/public/session";
import { type WorkspaceFolderSummary } from "@/features/workspace/public/queries";
import { type ProjectSummary } from "@/features/projects/public/projects";
import {
  type WorkGroup,
  type WorkIndexContent,
  type WorkFolder,
  type WorkProjectGroup,
  type WorkSession,
} from "@/features/navigation/domain/workIndex";
interface BuildWorkIndexInput {
  folders: readonly WorkspaceFolderSummary[] | undefined;
  projects: readonly ProjectSummary[] | undefined;
  sessions: readonly AgentSessionSummary[];
  readOutcomes: RunOutcomeReads;
  childFailureReads: ChildFailureReads;
  pendingReviews: ReadonlyMap<string, number>;
}

function compareTimeDesc(a: { time: string }, b: { time: string }): number {
  if (a.time === b.time) return 0;
  return a.time < b.time ? 1 : -1;
}

function comparePinnedFirst(a: WorkSession, b: WorkSession): number {
  if (Boolean(a.favorite) !== Boolean(b.favorite)) return a.favorite ? -1 : 1;
  return compareTimeDesc(a, b);
}

function toWorkSessionAttention(session: AgentSessionSummary): WorkSession["attention"] {
  if (session.status === "running") return "running";
  if (session.status === "waiting") return "waiting";
  return "none";
}

function toWorkSession(
  session: AgentSessionSummary,
  readOutcomes: RunOutcomeReads,
  childFailureReads: ChildFailureReads,
  pendingReviews: number | undefined,
): WorkSession {
  const outcome = session.lastRootOutcome;
  const unread = readOutcomes && outcome && outcome.type !== "canceled" &&
    !isRunOutcomeRead(readOutcomes[session.id], outcome);
  const childFailures = unreadChildFailures(session, childFailureReads);
  return {
    id: session.id,
    revision: session.revision,
    title: session.title,
    attention: toWorkSessionAttention(session),
    ...(unread && {
      unreadOutcome: { runId: outcome.runId, kind: outcome.type === "completed" ? "result" : "failure" },
    }),
    ...(childFailures.length > 0 && { childFailures }),
    ...(pendingReviews && { pendingReviews }),
    favorite: session.favorite,
    ...(session.projectId ? { projectId: session.projectId } : {}),
    workspacePath: session.workspace.path,
    time: session.time,
  };
}

function toWorkFolder(folder: WorkspaceFolderSummary): WorkFolder {
  return {
    id: folder.id,
    name: folder.name,
    cwdMissing: folder.cwdMissing,
  };
}

export function buildWorkIndex({
  folders,
  projects,
  sessions,
  readOutcomes,
  childFailureReads,
  pendingReviews,
}: BuildWorkIndexInput): WorkIndexContent {
  const recents = sessions.map((session) =>
    toWorkSession(session, readOutcomes, childFailureReads, pendingReviews.get(session.id)))
    .sort(compareTimeDesc);
  const byProject = new Map<string, WorkSession[]>();
  const byDirectory = new Map<string, WorkSession[]>();
  for (const session of recents) {
    if (session.projectId) {
      const members = byProject.get(session.projectId);
      if (members) members.push(session);
      else byProject.set(session.projectId, [session]);
      continue;
    }
    const key = session.workspacePath;
    const directory = byDirectory.get(key);
    if (directory) directory.push(session);
    else byDirectory.set(key, [session]);
  }

  // A folder whose Sessions all joined Projects has nothing left to show here.
  const groups: WorkGroup[] | undefined = folders?.flatMap((folder) => {
    const owned = byDirectory.get(folder.id) ?? [];
    if (owned.length === 0 && folder.sessionCount > 0) return [];
    return [
      {
        folder: toWorkFolder(folder),
        sessions: owned.sort(comparePinnedFirst),
      },
    ];
  });

  const projectGroups: WorkProjectGroup[] | undefined = projects?.map((project) => ({
    project: { id: project.id, name: project.name, archived: project.archived },
    sessions: (byProject.get(project.id) ?? []).sort(comparePinnedFirst),
  }));

  return { groups, projects: projectGroups, recents };
}
