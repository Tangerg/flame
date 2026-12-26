import type { Request } from "@flame/runtime-client/wire";
import type { AgentSessionView } from "@/features/agent/public/sessionView";

export function selectOpenRequests(view: AgentSessionView): ReadonlyMap<string, Request> {
  const answerable = view.requests.filter((request) => request.answer.condition);
  return new Map(answerable.map((request) => [request.itemId, request]));
}
