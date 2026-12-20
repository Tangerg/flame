import { type Plan as RuntimePlan, type PlanStep as RuntimePlanStep } from "@flame/runtime-client";
import { type AgentPlan, type PlanStep } from "@/features/agent/public/sessionView";
const PLAN_STATUS: Record<RuntimePlanStep["status"], PlanStep["status"]> = {
  completed: "done",
  in_progress: "active",
  pending: "pending",
};

export function runtimePlan(plan: RuntimePlan): AgentPlan {
  return {
    version: plan.version,
    steps: plan.steps.map((step) => ({
      id: step.id,
      text: step.description,
      status: PLAN_STATUS[step.status],
    })),
  };
}
