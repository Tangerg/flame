import {
  asSessionId,
  isErrorType,
  latestSessionOutcome,
  type FlameClient,
  type SessionCard,
  type Workspace,
  getWorkspace,
} from "@flame/runtime-client";
import type {
  AgentSessionSummary,
  AgentSessionChildFailure,
} from "@/features/agent/application/session/sessionQueries";

export async function readRuntimeSessionSummaries(
  client: FlameClient,
  signal?: AbortSignal,
): Promise<AgentSessionSummary[]> {
  const [cards, catalog] = await Promise.all([
    client.sessions.list(undefined, signal).autoPagingToArray(),
    client.workspaces.list(undefined, signal).autoPagingToArray(),
  ]);
  const byId = new Map(catalog.map((value) => [value.id, value]));
  return Promise.all(
    cards.map((card) =>
      runtimeSessionSummary(client, card, signal, byId.get(card.session.workspaceId ?? "")),
    ),
  );
}

export async function readRuntimeSessionSummary(
  client: FlameClient,
  sessionId: string,
  signal?: AbortSignal,
): Promise<AgentSessionSummary | null> {
  try {
    const session = await client.sessions.get(asSessionId(sessionId), signal);
    return runtimeSessionSummary(client, session.card, signal);
  } catch (error) {
    if (isErrorType(error, "not_found")) return null;
    throw error;
  }
}

async function failedChildren(client: FlameClient, card: SessionCard, signal?: AbortSignal) {
  const failures: AgentSessionChildFailure[] = [];
  const { id, historyId } = card.session;
  if (!card.activeRootId && card.lastRoot?.inherited) return failures;
  const root = card.activeRootId ?? card.lastRoot?.id;
  if (!root) return failures;
  for await (const child of client.runs.list(
    {
      sessionId: asSessionId(id),
      historyId,
      rootRunId: root,
      includeChildren: true,
      status: ["finished"],
    },
    signal,
  )) {
    if (
      !child.parentRunId ||
      child.rootRunId !== root ||
      !child.spawnedByItemId ||
      !child.finishedAt ||
      !child.outcome
    ) {
      continue;
    }
    const type = child.outcome.kind;
    if (type !== "failed" && type !== "timedOut" && type !== "lost") continue;
    const label = child.taskLabel;
    failures.push({
      runId: child.id,
      ordinal: child.ordinal,
      rootRunId: child.rootRunId,
      type,
      activityAt: child.finishedAt,
      ...(typeof label === "string" && { taskLabel: label }),
    });
  }
  return failures;
}

export async function runtimeSessionSummary(
  client: FlameClient,
  card: SessionCard,
  signal?: AbortSignal,
  known?: Workspace,
): Promise<AgentSessionSummary> {
  const { session, activity, preferences, lastRoot } = card;
  const workspace =
    known ??
    (session.workspaceId ? await getWorkspace(client, session.workspaceId, signal) : undefined);
  const childFailures = card.hasFailedChild ? await failedChildren(client, card, signal) : [];
  const latest = latestSessionOutcome(card);
  return {
    id: session.id,
    historyId: session.historyId,
    isolated: session.isolated,
    lastRootId: lastRoot?.id,
    version: session.version,
    title: session.title,
    status: activity,
    preferences,
    defaults: card.defaults,
    ...(latest && {
      lastRootOutcome: {
        runId: latest.runId,
        ordinal: latest.ordinal,
        type: latest.outcome.kind,
        activityAt: latest.activityAt,
      },
    }),
    ...(childFailures.length && { childFailures }),
    workspace: {
      id: session.workspaceId,
      kind: workspace?.kind,
      repositoryId: workspace?.repositoryId,
      path: workspace?.root.hostPath ?? "",
      availability:
        workspace?.state === "ready" && workspace.root.hostPath ? "available" : "unavailable",
    },
    ...(session.projectId && { projectId: session.projectId }),
    time: session.lastActivityAt,
  };
}
