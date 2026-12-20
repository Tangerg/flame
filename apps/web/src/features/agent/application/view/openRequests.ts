import type { Request } from "@flame/runtime-client/wire";
import type { AgentSessionView } from "@/features/agent/public/sessionView";

export function selectOpenRequests(view: AgentSessionView): ReadonlyMap<string, Request> {
  const set = view.openSet;
  return new Map(set?.condition ? set.requests.map((request) => [request.itemId, request]) : []);
}
