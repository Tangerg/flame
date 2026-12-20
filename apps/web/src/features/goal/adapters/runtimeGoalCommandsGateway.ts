import { type AgentAccess } from "@/features/agent/public/agent";
import { type RuntimeServerScope } from "@/features/connection/public/services";
import {
  type SessionKey,
  createMutationSettler,
  type Goal,
  type GoalTarget,
  type FlameClient,
  type SessionView,
  type MutationSettler,
} from "@flame/runtime-client";
import { type GoalCommandsGateway } from "@/features/goal/application/ports/goalCommandsGateway";
import { type GoalCommandOwner } from "@/features/goal/application/goalCommands";
import { GOAL_MATERIAL, type GoalReadModel } from "@/features/goal/application/goalReadModel";
function toGoalReadModel(goal: Goal): GoalReadModel {
  return {
    sessionId: goal.sessionId,
    historyId: goal.historyId,
    goalId: goal.goalId,
    version: goal.version,
    currentRunId: goal.currentRunId,
    author: goal.author,
    objective: goal.objective,
    status: goal.status,
    ...(goal.reason ? { reason: { ...goal.reason } } : {}),
    createdAt: goal.createdAt,
  };
}

function assertGoalSession(context: SessionKey, goal: Goal) {
  if (goal.sessionId !== context.sessionId || goal.historyId !== context.historyId) {
    throw new Error("Goal command returned a different session history");
  }
}

class RuntimeGoalCommandsGateway implements GoalCommandsGateway {
  readonly #reads = new AbortController();
  readonly #runtimeClient: () => FlameClient;
  readonly #mutations: MutationSettler = createMutationSettler();

  constructor(runtimeClient: () => FlameClient) {
    this.#runtimeClient = runtimeClient;
  }

  async start(input: Parameters<GoalCommandsGateway["start"]>[0]) {
    const { sessionId, historyId } = input;
    const goals = this.#runtimeClient().goals;
    const slot = await goals.get({ sessionId, historyId }, this.#reads.signal);
    const goal = await this.#mutations.settle((signal) =>
      goals.start({ ...input, slotVersion: slot.version }, signal),
    );
    assertGoalSession(input, goal);
  }

  async update(input: Parameters<GoalCommandsGateway["update"]>[0]) {
    const goal = await this.#mutations.settle((signal) =>
      this.#runtimeClient().goals.revise(input, signal),
    );
    assertGoalSession(input, goal);
  }

  async clear(target: GoalTarget) {
    await this.#mutations.settle((signal) => this.#runtimeClient().goals.clear(target, signal));
  }

  async stop(target: GoalTarget) {
    await this.#mutations.settle((signal) => this.#runtimeClient().goals.stop(target, signal));
  }

  async resume(target: GoalTarget) {
    const goal = await this.#mutations.settle((signal) =>
      this.#runtimeClient().goals.resume(target, signal),
    );
    assertGoalSession(target, goal);
  }

  dispose(): void {
    this.#reads.abort();
    this.#mutations.dispose();
  }
}

export function bindGoalRuntime(
  agentAccess: AgentAccess,
  runtimeClient: () => FlameClient,
  commandOwner: GoalCommandOwner,
  scope: RuntimeServerScope,
): () => void {
  const replaceTarget = () =>
    commandOwner.replaceTarget(() => new RuntimeGoalCommandsGateway(runtimeClient));
  replaceTarget();
  const unsubscribe = scope.subscribeReplacement(replaceTarget);
  const disposeSharedMaterial = agentAccess.registerAgentSessionSharedMaterial<SessionView>(
    GOAL_MATERIAL,
    (_sessionId, snapshot) => ({
      historyId: snapshot.info.card.session.historyId,
      current: snapshot.info.current.goal ? toGoalReadModel(snapshot.info.current.goal) : null,
    }),
  );
  return () => {
    unsubscribe();
    disposeSharedMaterial();
    commandOwner.retireTarget();
  };
}
