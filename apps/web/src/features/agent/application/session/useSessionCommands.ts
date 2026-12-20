import { useCallback } from "react";
import { useAgentDependencies } from "../agentContext";
import { type AgentRuntimeGateway } from "../runtimeGateway";
import { createSessionInWorkspace, type CreateSessionOptions } from "./createSession";
import { forkSession } from "./forkSession";

export function useCreateSession() {
  const agent = useAgentDependencies();
  return useCallback(
    (options: CreateSessionOptions) => createSessionInWorkspace(agent, options),
    [agent],
  );
}

export function useSessionFork() {
  const agent = useAgentDependencies();
  return {
    preview: useCallback(
      (id: string, signal?: AbortSignal) => {
        const owner = agent.commands.current();
        return owner.run(() => agent.runtime.previewSessionFork(id, signal));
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
    confirm: useCallback(
      (request: Parameters<AgentRuntimeGateway["forkSession"]>[0]) =>
        forkSession(agent, request, "caller"),
      [agent],
    ),
  };
}
