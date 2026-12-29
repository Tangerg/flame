import { useCallback } from "react";
import { useAgentDependencies } from "../agentContext";
import type { HistoryPreview } from "@flame/runtime-client/wire";
import type { ObservedSession } from "@/features/agent/public/sessionView";
import type { AgentRuntimeGateway, SessionForkReview } from "../runtimeGateway";
import { reportSessionError } from "./reportSessionError";
import { forkSession, previewSessionFork } from "./forkSession";
import { knownAgentSessions } from "./sessionQueries";
import { isSessionHidden } from "./sessionListVisibility";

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
        return owner.run(async (active) => {
          const trees = await agent.runtime.listAvailableTaskWorktrees(
            workspaceId,
            signal ? AbortSignal.any([active, signal]) : active,
          );
          const hidden = agent.state.getHiddenSessions();
          const titles = new Map<string, string>();
          for (const session of knownAgentSessions()) {
            const id = session.workspace.id;
            if (id && session.title && !titles.has(id) && !isSessionHidden(session, hidden)) {
              titles.set(id, session.title);
            }
          }
          return trees.map((tree) => ({ ...tree, title: titles.get(tree.workspaceId) }));
        });
      },
      [agent],
    ),
    confirm: useCallback((review: HistoryPreview) => forkSession(agent, review), [agent]),
  };
}
