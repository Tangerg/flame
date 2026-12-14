import { compareRuntimeInstants } from "@flame/runtime-client";
import {
  isRunOutcomeRead,
  isSessionHidden,
  unreadChildFailures,
  type AgentSessionSummary,
  type ChildFailureReads,
  type HiddenSessions,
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
  hiddenSessions: HiddenSessions;
  readOutcomes: RunOutcomeReads;
  childFailureReads: ChildFailureReads;
  pendingReviews: ReadonlyMap<string, number>;
}

function pinnedFirst(a: WorkSession, b: WorkSession): number {
  return Number(Boolean(b.favorite)) - Number(Boolean(a.favorite));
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
    status: session.status,
    lastRootOutcome: outcome,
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
  hiddenSessions,
  readOutcomes,
  childFailureReads,
  pendingReviews,
}: BuildWorkIndexInput): WorkIndexContent {
  const projectNames = new Map(projects?.map(({ id, name }) => [id, name]));
  const catalog = sessions
    .map((session) => ({
      ...toWorkSession(session, readOutcomes, childFailureReads, pendingReviews.get(session.id)),
      projectName: session.projectId ? projectNames.get(session.projectId) : undefined,
    }))
    .sort((a, b) => compareRuntimeInstants(b.time, a.time));
  const byProject = new Map<string, WorkSession[]>();
  const byDirectory = new Map<string, WorkSession[]>();
  const recents: WorkSession[] = [];
  const hidden: WorkSession[] = [];
  const ungrouped: WorkSession[] = [];
  const folderIds = new Set(folders?.map(({ id }) => id));
  const indexedDirectories = new Set<string>();
  for (const session of catalog) {
    if (!session.projectId) indexedDirectories.add(session.workspacePath);
    if (isSessionHidden(session, hiddenSessions)) {
      hidden.push(session);
      continue;
    }
    recents.push(session);
    // Session history can arrive before either catalog or outlive a missing group.
    if (session.projectId ? !projectNames.has(session.projectId) : !folderIds.has(session.workspacePath))
      ungrouped.push(session);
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
    if (!indexedDirectories.has(folder.id) && folder.sessionCount > 0) return [];
    return [
      {
        folder: toWorkFolder(folder),
        sessions: owned.sort(pinnedFirst),
      },
    ];
  });

  const projectGroups: WorkProjectGroup[] | undefined = projects?.map((project) => ({
    project: { id: project.id, name: project.name, archived: project.archived },
    sessions: (byProject.get(project.id) ?? []).sort(pinnedFirst),
  }));

  return { groups, projects: projectGroups, recents, ungrouped, hidden };
}
