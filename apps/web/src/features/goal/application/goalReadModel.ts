import type { WorkflowAuthor } from "@/features/plugins/public/workflows";
import { type GoalTarget, type GoalStatus, type GoalReason } from "@flame/runtime-client/wire";
export type { GoalStatus };

interface GoalUsage {
  runs: number;
  costUsd?: number;
  steps: number;
}

export interface GoalReadModel extends GoalTarget {
  author?: WorkflowAuthor;
  objective: string;
  status: GoalStatus;
  reason?: GoalReason;
  used: GoalUsage;
  createdAt: string;
}

// The Session shared-material path every Goal projection is published under.
export const GOAL_MATERIAL = "goal";

export const GOAL_SLASH_COMMAND = "/goal";

export type GoalMaterial = GoalReadModel | null;

export function goalCanResume(goal: GoalReadModel): boolean {
  return goal.status === "paused" || goal.status === "blocked";
}

export function goalIsActive(goal: GoalReadModel): boolean {
  return goal.status === "active";
}

export function goalCanEdit(goal: GoalReadModel): boolean {
  return goal.status !== "completing";
}

export function goalCanChangeStatus(goal: GoalReadModel): boolean {
  return goalIsActive(goal) || goalCanResume(goal);
}
