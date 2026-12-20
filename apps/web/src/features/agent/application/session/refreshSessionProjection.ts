import { measureSessionProjection } from "@/lib/metrics";

import type { SessionView } from "@flame/runtime-client/wire";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type AgentSessionView } from "@/features/agent/public/sessionView";
import { ASYNC_OWNERSHIP_RETIRED as ABORTED, settleBeforeAbort } from "@/lib/asyncOwnership";
import {
  type HistoryRefresh,
  type SessionProjectionSynchronizationOwnership,
} from "@/features/agent/application/session/sessionAccess";
import { type AgentSessionMaterialRead } from "@/features/agent/application/runtimeGateway";

import { projectAgentSessionSnapshot } from "@/features/agent/application/session/sessionSnapshot";
import { reconcileSteerMessages } from "@/features/agent/application/view/viewMutations";
import { restoreUnresolvedSteers } from "@/features/agent/application/input/steering";
interface RefreshSessionProjectionOptions {
  baseline?: SessionView;
  history?: HistoryRefresh;
  canCommit?: () => boolean;
  signal?: AbortSignal;
}

interface AgentSessionProjectionRevalidation {
  authoritativeView: AgentSessionView;
  committed: boolean;
}

export async function refreshAgentSessionProjection(
  agentAccess: AgentDependencies,
  sessionId: string,
  options: RefreshSessionProjectionOptions = {},
): Promise<AgentSessionView | null> {
  const result = await revalidateAgentSessionProjection(agentAccess, sessionId, options);
  return result?.committed ? result.authoritativeView : null;
}

export async function revalidateAgentSessionProjection(
  agentAccess: AgentDependencies,
  sessionId: string,
  options: RefreshSessionProjectionOptions = {},
): Promise<AgentSessionProjectionRevalidation | null> {
  return revalidateAgentSessionMaterial(
    agentAccess,
    sessionId,
    () => agentAccess.runtime.loadSessionSnapshot(sessionId, options.signal, options.baseline),
    options,
  );
}

export async function revalidateAgentSessionMaterial(
  agentAccess: AgentDependencies,
  sessionId: string,
  readMaterial: () => Promise<AgentSessionMaterialRead | null>,
  options: RefreshSessionProjectionOptions = {},
): Promise<AgentSessionProjectionRevalidation | null> {
  const viewPort = agentAccess.view;
  const token = viewPort.beginViewRefresh(sessionId, options.history ?? "retain");
  if (!token) return null;

  const read = readMaterial();
  const material = options.signal ? await settleBeforeAbort(read, options.signal) : await read;
  if (material === ABORTED) return null;
  if (!material || (options.canCommit && !options.canCommit())) return null;
  const projected = measureSessionProjection(() => projectAgentSessionSnapshot(material.snapshot));
  const shared = material.projectAssociatedSharedMaterial(projected.shared);
  const view = shared === projected.shared ? projected : { ...projected, shared };
  const previous = viewPort.getSession(sessionId)?.view;
  const reconciled = previous ? reconcileSteerMessages(previous, view) : view;
  const committed = viewPort.commitViewRefresh(
    sessionId,
    token,
    reconciled,
    material.unresolvedOpenings,
  );
  if (committed) {
    for (const steer of material.retiredSteers ?? []) viewPort.appendRetiredSteer(sessionId, steer);
    if (material.unresolvedSteers?.length)
      restoreUnresolvedSteers(agentAccess, sessionId, material.unresolvedSteers);
    material.acknowledgeRecoveredCommands?.();
  }
  return {
    authoritativeView: view,
    committed,
  };
}

interface MountedAgentSessionSynchronization {
  sessionIds?: readonly string[];
  ownership: SessionProjectionSynchronizationOwnership;
}

function synchronizeMountedAgentSession(
  agentAccess: AgentDependencies,
  sessionId: string,
  ownership: SessionProjectionSynchronizationOwnership,
): Promise<boolean> {
  const entry = agentAccess.view.getSession(sessionId);
  if (!entry) return Promise.resolve(false);
  if (entry.synchronize) return entry.synchronize(ownership);
  if (ownership === "retire-live") return Promise.resolve(false);
  return refreshAgentSessionProjection(agentAccess, sessionId).then((view) => view !== null);
}

export function synchronizeMountedAgentSessions(
  agentAccess: AgentDependencies,
  request: MountedAgentSessionSynchronization,
): readonly string[] {
  const sessions = agentAccess.view.getSessions();
  const mountedIds = Object.keys(sessions);
  const requested = request.sessionIds ? new Set(request.sessionIds) : null;
  const targets = requested
    ? mountedIds.filter((sessionId) => requested.has(sessionId))
    : mountedIds;
  if (request.ownership === "replace-live" || request.ownership === "retire-live") {
    agentAccess.view.retireProjectionGeneration(targets);
  }
  if (request.ownership === "replace-server") {
    agentAccess.view.replaceServerScope(targets);
  }
  for (const sessionId of targets) {
    void synchronizeMountedAgentSession(agentAccess, sessionId, request.ownership);
  }
  return targets;
}
