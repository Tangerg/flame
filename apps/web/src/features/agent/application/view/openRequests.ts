import type { Request } from "@flame/runtime-client/wire";
import type { AgentSessionView } from "@/features/agent/public/sessionView";

/** What waits for the reader, by the items that wait for it. */
export function selectOpenRequests(view: AgentSessionView): ReadonlyMap<string, Request> {
  const open = new Map<string, Request>();
  for (const request of view.requests) {
    if (!request.answer.condition) continue;
    open.set(request.itemId, request);
    const asking = askingCallId(view, request);
    if (asking) open.set(asking, request);
  }
  return open;
}

/** The call of an MCP server waits with the question it asks. A Run has one call at a time. */
function askingCallId(view: AgentSessionView, request: Request): string | undefined {
  if (request.kind !== "question" || !request.options.asker) return undefined;
  for (const { runId, blocks } of view.messages) {
    if (runId !== request.runId) continue;
    for (const block of blocks) {
      const call = block.kind === "tool" ? view.toolCalls[block.itemId] : undefined;
      if (call?.status === "running" && call.source?.origin === "mcp") return call.id;
    }
  }
}
