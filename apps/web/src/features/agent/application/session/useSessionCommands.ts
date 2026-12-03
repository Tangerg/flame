import { useCallback } from "react";
import type { ForkWorktreeConfirmation } from "@flame/runtime-client/wire";
import { useAgentDependencies } from "../agentContext";
import { createSessionInWorkspace, type CreateSessionOptions } from "./createSession";
import { forkSessionAt } from "./forkSession";
import { invalidateAgentSessions } from "./sessionQueries";

export function useCreateSession() {
  const agent = useAgentDependencies();
  return useCallback(
    (options: CreateSessionOptions) => createSessionInWorkspace(agent, options),
    [agent],
  );
}

export function useForkSession(): (id: string) => Promise<void> {
  const agent = useAgentDependencies();
  return useCallback((id) => forkSessionAt(agent, id), [agent]);
}

export function useSessionWorktreeFork() {
  const agent = useAgentDependencies();
  return {
    preview: useCallback(
      (id: string, signal?: AbortSignal) => {
        const owner = agent.commands.current();
        return owner.settle(agent.runtime.previewSessionFork(id, signal));
      },
      [agent],
    ),
    confirm: useCallback(
      (id: string, worktree: ForkWorktreeConfirmation) => {
        const owner = agent.commands.current();
        return owner.runSessionFork(worktree.id, async () => {
          const fork = await agent.runtime.forkSession({ sessionId: id, worktree });
          owner.assertCurrent();
          agent.state.selectSession(fork);
          invalidateAgentSessions([fork]);
        });
      },
      [agent],
    ),
  };
}
