import { useCallback } from "react";
import { useAgentDependencies } from "../agentContext";
import type { HistoryPreview } from "@flame/runtime-client/wire";
import type { ObservedSession } from "@/features/agent/public/sessionView";
import { type AgentRuntimeGateway, type SessionForkReview } from "../runtimeGateway";
import { reportSessionError } from "./reportSessionError";
import { forkSession, previewSessionFork } from "./forkSession";

export function useSetSessionModel() {
  const agent = useAgentDependencies();
  return useCallback(
    async (input: Parameters<AgentRuntimeGateway["setSessionModel"]>[0]) => {
      const owner = agent.commands.current();
      try {
        await owner.serializeSessionEdit(input.sessionId, () =>
          agent.runtime.setSessionModel(input),
        );
      } catch (error) {
        if (owner.isCurrent()) reportSessionError(agent.notifications, "model", error);
      }
    },
    [agent],
  );
}

export function useSessionFork() {
  const agent = useAgentDependencies();
  return {
    preview: useCallback(
      (source: ObservedSession, kind: SessionForkReview["kind"], signal?: AbortSignal) => {
        const owner = agent.commands.current();
        return owner.run((active) =>
          previewSessionFork(
            agent.runtime,
            source,
            kind,
            signal ? AbortSignal.any([active, signal]) : active,
          ),
        );
      },
      [agent],
    ),
    listWorktrees: useCallback(
      (workspaceId: string, signal?: AbortSignal) => {
        const owner = agent.commands.current();
        return owner.run(() => agent.runtime.listAvailableTaskWorktrees(workspaceId, signal));
      },
      [agent],
    ),
    confirm: useCallback((review: HistoryPreview) => forkSession(agent, review), [agent]),
  };
}
