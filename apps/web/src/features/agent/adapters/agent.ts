import { createElement, type ReactNode } from "react";
import { AgentScope } from "@/features/agent/application/agentContext";
import { createAgentAccess } from "@/features/agent/application/agentAccess";
import { type FlameClient } from "@flame/runtime-client";
import { type Navigator } from "@/lib/navigation";
import {
  followRuntime,
  type RuntimeStream,
  type RuntimeServerScope,
} from "@/features/connection/public/services";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { createAgentCommands } from "@/features/agent/application/agentCommandOwner";
import { createAgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { resumeInput } from "@/features/agent/application/input/resumeInput";
import { AnswerDrafts } from "@/features/agent/application/hitl/answerDrafts";
import { ApprovalActionRegistry } from "@/features/agent/application/hitl/approvalActions";
import { createAgentSessionStore } from "@/features/agent/adapters/agentSessionStore";
import { createAgentStore } from "@/features/agent/adapters/agentStore";
import { createAgentState } from "@/features/agent/adapters/agentStatePorts";
import { RuntimeAgentGateway } from "@/features/agent/adapters/agentRuntimeGateway";
import { RuntimeRunStops } from "@/features/agent/adapters/runtimeRunStops";
import { agentProblemFromRpcFailure } from "@/features/agent/adapters/rpcProblem";
import { createActiveSessionObservation } from "@/features/agent/adapters/activeSessionObservation";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
export function createAgent(
  client: () => FlameClient,
  navigation: Navigator,
  stream: RuntimeStream,
  scope: RuntimeServerScope,
  notifications: NotificationFeed,
) {
  const { access, Provider, start, dispose } = composeAgent(
    client,
    navigation,
    stream,
    scope,
    notifications,
  );
  return { access, Provider, start, dispose };
}
export type AgentOwner = ReturnType<typeof createAgent>;

// The UI lab replaces dependencies of this one composition; createAgent exposes only the owner surface.
export function composeAgent(
  client: () => FlameClient,
  navigation: Navigator,
  stream: RuntimeStream,
  scope: RuntimeServerScope,
  notifications: NotificationFeed,
) {
  const sessions = createAgentSessionStore();
  const projection = createAgentStore(sessions);
  const state = createAgentState(navigation, sessions, projection);
  const commands = createAgentCommands();
  const sharedMaterial = createAgentSharedMaterial();
  const gateway = new RuntimeAgentGateway(client, sharedMaterial, commands);
  commands.replace();
  const runOpenings = gateway.runOpenings;
  const stops = new RuntimeRunStops(client, stream, state.view, (sessionId, error) => {
    console.error("[agent] a Run could not be stopped:", sessionId, error);
    const problem = agentProblemFromRpcFailure(error);
    if (problem) projection.store.getState().setCommandError(sessionId, problem);
  });
  const answers = new AnswerDrafts(state.view);
  const approvalActions = new ApprovalActionRegistry();
  const sessionDependencies = () => ({
    agentAccess: dependencies,
    projection,
    runOpenings,
  });
  const useObserveActiveSession = createActiveSessionObservation(
    sessionDependencies,
    client,
    stream.reportConnectionLoss,
  );
  let dependencies: AgentDependencies = {
    notifications,
    connection: stream,
    state: state.state,
    view: state.view,
    useObserveActiveSession,
    runtime: gateway,
    commands,
    stops,
    sharedMaterial,
    answers,
    approvalActions,
  };
  let access = createAgentAccess(dependencies);
  const leave: Array<() => void> = [];
  let started = false;
  let disposed = false;
  return {
    get access() {
      return access;
    },
    get dependencies() {
      return dependencies;
    },
    set dependencies(next: AgentDependencies) {
      dependencies = next;
      access = createAgentAccess(next);
    },
    sessions,
    projection,
    sessionDependencies,
    Provider({ children }: { children: ReactNode }) {
      return createElement(AgentScope, { dependencies, access }, children);
    },
    start() {
      if (disposed) throw new Error("Agent is disposed");
      if (started) return;
      started = true;
      leave.push(
        scope.followStore(state.restoreRuntimeStore),
        scope.subscribeReplacement(() => {
          state.retirePendingSessionOpen();
          gateway.replaceServerScope();
          stops.forget();
          commands.replace();
        }),
        followRuntime(stream, stream.connectionGeneration, (generation) => {
          if (!generation) return;
          resumeInput(dependencies);
          stops.resume();
        }),
      );
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      for (const stop of leave.splice(0).reverse()) stop();
      answers.retire();
      sharedMaterial.dispose();
      commands.dispose();
      stops.dispose();
      gateway.dispose();
      state.dispose();
      projection.dispose();
    },
  };
}
