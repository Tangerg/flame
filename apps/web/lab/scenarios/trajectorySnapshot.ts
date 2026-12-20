import type { Trace, Invocation } from "@flame/runtime-client/wire";
import type { RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
export function visualCalls(snapshot: RuntimeAgentSessionSnapshot): Invocation[] {
  const run = snapshot.runs[0];
  if (!run) return [];
  const base = {
    runId: run.id,
    sessionId: run.sessionId,
    historyId: run.historyId,
    requested: run.model,
    origin: "run",
  };
  return [
    {
      ...base,
      id: "call_visual_inspect",
      state: "completed",
      startedAt: "2026-07-31T08:00:01.000Z",
      endedAt: "2026-07-31T08:00:02.420Z",
      firstOutputMs: 320,
      usage: { input: "24000", output: "310", cacheRead: "18000", completeness: "complete" },
    },
    {
      ...base,
      id: "call_visual_recovered",
      state: "unknown",
      startedAt: "2026-07-31T08:00:06.000Z",
      endedAt: "2026-07-31T08:01:00.000Z",
    },
  ];
}
export function visualTrajectory(snapshot: RuntimeAgentSessionSnapshot): Trace[] {
  function recorded(
    type: string,
    id: string,
    sessionId: string,
    occurredAt: string,
    summary: string,
  ): Trace {
    return {
      id: type + ":" + id,
      kind: type.toLowerCase(),
      sessionId,
      occurredAt,
      summary,
      evidence: [{ type, id }],
      effects: [],
      annotations: [],
    };
  }
  const entries: Trace[] = [
    ...snapshot.runs.map((run) => ({
      ...recorded("Run", run.id, run.sessionId, run.createdAt, run.status),
      runId: run.id,
    })),
    ...snapshot.items.map((item) => ({
      ...recorded("Item", item.id, item.sessionId, item.createdAt, item.kind + " · " + item.state),
      runId: item.runId,
      itemId: item.id,
    })),
    ...visualCalls(snapshot).map((call) => ({
      ...recorded(
        "Invocation",
        call.id,
        call.sessionId,
        call.startedAt,
        call.origin + " · " + call.state,
      ),
      runId: call.runId,
      callId: call.id,
    })),
  ];
  return entries.sort(
    (a, b) => Date.parse(a.occurredAt) - Date.parse(b.occurredAt) || a.id.localeCompare(b.id),
  );
}
