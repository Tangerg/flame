import { measureSessionProjection } from "@/lib/metrics";

import type { SessionView } from "@flame/runtime-client/wire";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { ASYNC_OWNERSHIP_RETIRED as ABORTED, settleBeforeAbort } from "@/lib/asyncOwnership";
import {
  type HistoryRefresh,
  type SessionProjectionSynchronizationOwnership,
} from "@/features/agent/application/session/sessionAccess";

import { projectAgentSessionSnapshot } from "@/features/agent/application/session/sessionSnapshot";
import {
  retainLocalMessages,
  shareUnchanged,
} from "@/features/agent/application/view/viewMutations";
import { restoreUnresolvedSteers } from "@/features/agent/application/input/steering";
import { steerMessageId } from "@/features/agent/application/view/optimisticMessageIdentity";
interface RefreshSessionProjectionOptions {
  baseline?: SessionView;
  history?: HistoryRefresh;
  canCommit?: () => boolean;
  signal?: AbortSignal;
}

export async function refreshAgentSessionProjection(
  agentAccess: AgentDependencies,
  sessionId: string,
  options: RefreshSessionProjectionOptions = {},
): Promise<SessionView | null> {
  const viewPort = agentAccess.view;
  const token = viewPort.beginViewRefresh(sessionId, options.history ?? "retain");
  if (!token) return null;

  const read = agentAccess.runtime.loadSessionSnapshot(sessionId, options.signal, options.baseline);
  const material = options.signal ? await settleBeforeAbort(read, options.signal) : await read;
  if (material === ABORTED) return null;
  if (!material || (options.canCommit && !options.canCommit())) return null;
  const projected = measureSessionProjection(() => projectAgentSessionSnapshot(material.snapshot));
  const shared = material.projectAssociatedSharedMaterial(projected.shared);
  const view = shared === projected.shared ? projected : { ...projected, shared };
  const previous = viewPort.getSession(sessionId)?.view;
  const commit = viewPort.commitViewRefresh(
    sessionId,
    token,
    previous ? shareUnchanged(previous, retainLocalMessages(previous, view)) : view,
    material.unresolvedOpenings,
  );
  if (commit === "outdated") return refreshAgentSessionProjection(agentAccess, sessionId, options);
  if (commit === "superseded") return null;
  for (const steer of material.retiredSteers ?? []) viewPort.appendRetiredSteer(sessionId, steer);
  for (const { idempotencyKey, userItemId } of material.recordedSteers ?? [])
    agentAccess.commands.current().acceptSteer(steerMessageId(idempotencyKey), userItemId);
  if (material.unresolvedSteers?.length)
    restoreUnresolvedSteers(agentAccess, sessionId, material.unresolvedSteers);
  material.acknowledgeRecoveredCommands?.();
  return material.observed;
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
  // Catalog invalidation keeps background views current. A bound Session
  // already observes the same commits.
  const targets = mountedIds.filter(
    (sessionId) =>
      (!requested || requested.has(sessionId)) &&
      (request.ownership !== "after-live" || !sessions[sessionId]?.synchronize),
  );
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
