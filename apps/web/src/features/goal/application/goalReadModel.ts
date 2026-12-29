import type { Goal, GoalStatus, GoalTarget } from "@flame/runtime-client/wire";
export type { GoalStatus };

export type GoalReadModel = Pick<
  Goal,
  keyof GoalTarget | "author" | "objective" | "status" | "reason" | "actions" | "createdAt"
>;

/** The Session shared-material path every Goal projection is published under. */
export const GOAL_MATERIAL = "goal";

export const GOAL_SLASH_COMMAND = "/goal";

export interface GoalMaterial {
  historyId: string;
  current: GoalReadModel | null;
}
