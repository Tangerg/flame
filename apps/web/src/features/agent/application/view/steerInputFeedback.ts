import { type Message } from "@/features/agent/public/sessionView";
export type SteerInputFeedback =
  "pending" | "unknown" | "accepted" | "applied" | "notApplied" | "retired";

export function steerInputFeedback(message: Message): SteerInputFeedback | undefined {
  if (!message.steer) return undefined;
  if (message.steer.receipt === "retired") return "retired";
  if (message.runId === message.steer.runId) return "applied";
  return message.steer.application ?? message.steer.receipt ?? message.steer.delivery;
}

export function hasSettledSteerFeedback(message: Message): boolean {
  const feedback = steerInputFeedback(message);
  return feedback === "applied" || feedback === "notApplied" || feedback === "retired";
}
