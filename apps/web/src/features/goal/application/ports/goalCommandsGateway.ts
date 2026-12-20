import type { GoalTarget, StartGoalRequest, ReviseGoalRequest } from "@flame/runtime-client/wire";

export type StartObjective = Omit<StartGoalRequest, "slotVersion">;
export interface GoalCommandsGateway {
  start(input: StartObjective): Promise<void>;
  update(input: ReviseGoalRequest): Promise<void>;
  clear(target: GoalTarget): Promise<void>;
  stop(target: GoalTarget): Promise<void>;
  resume(target: GoalTarget): Promise<void>;
  dispose(): void;
}
