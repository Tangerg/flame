import type { HistoryPreview } from "@flame/runtime-client/wire";
import type { AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import type {
  AgentRuntimeGateway,
  SessionForkReview,
} from "@/features/agent/application/runtimeGateway";
import { reportSessionError } from "@/features/agent/application/session/reportSessionError";
import type { ObservedSession } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";

export function previewSessionFork(
  runtime: AgentRuntimeGateway,
  source: ObservedSession,
  target: SessionForkReview["kind"] | { fromRunId: string },
  signal?: AbortSignal,
) {
  const { id, historyId, version, workspaceId, projectId, isolated } = source;
  return runtime.previewSessionFork(
    {
      sessionId: id,
      historyId,
      sourceVersion: version,
      kind: "fork",
      boundary:
        typeof target === "string"
          ? { position: "latest" }
          : { position: "through", runId: target.fromRunId },
      destination: { workspaceId, projectId, isolated },
      newTask: target === "new",
    },
    signal,
  );
}

export function forkThroughRun(
  agent: AgentDependencies,
  source: ObservedSession,
  fromRunId: string,
): Promise<void> {
  const owner = agent.commands.current();
  const key = tupleKey(source.id, source.historyId, source.version, fromRunId);
  return owner
    .runSessionFork(source.id, key, async (signal) => {
      const { review } = await previewSessionFork(agent.runtime, source, { fromRunId }, signal);
      owner.assertCurrent();
      await openFork(agent, owner, review);
    })
    .catch((error: unknown) => {
      if (owner.isCurrent()) reportSessionError(agent.notifications, "fork", error);
    });
}

export function forkSession(agent: AgentDependencies, review: HistoryPreview): Promise<void> {
  const owner = agent.commands.current();
  return owner.runSessionFork(review.proposal.sessionId, review.preview.id, () =>
    openFork(agent, owner, review),
  );
}

async function openFork(
  { runtime, state }: AgentDependencies,
  owner: AgentCommandOwner,
  review: HistoryPreview,
) {
  const forkedId = await runtime.forkSession(review);
  owner.assertCurrent();
  state.selectSession(forkedId);
}
