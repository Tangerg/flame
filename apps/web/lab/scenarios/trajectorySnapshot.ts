import type {
  Attempt,
  AttemptState,
  Effect,
  Invocation,
  Item,
  ModelInvocationState,
  Outcome,
  Run,
  RunDetail,
  Trace,
} from "@flame/runtime-client/wire";
import {
  RUNTIME_AGENT_SESSION_SNAPSHOTS,
  message,
  run,
  toolBody,
  type RuntimeAgentSessionSnapshot,
} from "./agentSessionSnapshots";

const at = (time: number) => new Date(time).toISOString();

interface Step {
  item: Item;
  /** Milliseconds the model took to decide on it, and the step itself then took. */
  thinking?: number;
  working?: number;
}

function recordTurn(id: string, start: string, steps: Step[], outcome: Outcome) {
  let clock = Date.parse(start) + 1;
  const items = steps.map(({ item, thinking = 0, working = 0 }): Item => {
    clock += thinking;
    const createdAt = at(clock);
    clock += working;
    const finishedAt = at(clock);
    const body =
      item.body.type === "tool"
        ? {
            ...item.body,
            decisions: item.body.decisions.map((decision) => ({ ...decision, at: finishedAt })),
          }
        : item.body;
    return { ...item, runId: id, createdAt, finishedAt, body };
  });
  // A restart finds a lost Run some time after its last step.
  const finishedAt = at(outcome.kind === "lost" ? clock + 41_000 : clock);
  return { run: run("finished", { id, createdAt: start, finishedAt, outcome }), items };
}

const tool = (id: string, body: ReturnType<typeof toolBody>): Item => ({
  ...message("user", id, ""),
  kind: "tool",
  body,
});

const STORE_TESTS = Array.from(
  { length: 24 },
  (_, line) =>
    `${String(line + 188).padStart(4)}  ${
      line % 6 === 0
        ? `func TestCommit${["Atomicity", "Idempotency", "Rollback", "Receipt"][line / 6]}(t *testing.T) {`
        : "\tstore := openStore(t)"
    }`,
).join("\n");

const UNCONFIRMED: Effect = {
  id: "effect_visual_suite",
  kind: "process",
  state: "unknown",
  subject: { type: "process", id: "process_visual_suite" },
  updatedAt: "2026-07-31T08:00:16.000Z",
  problem: {
    code: "termination",
    message: "The test process kept running after its shell was stopped.",
    recovery: "lookup",
  },
};

const COMPACTION: Item = {
  ...message("assistant", "item_compaction", ""),
  kind: "compaction",
  body: {
    type: "compaction",
    reason: "context_limit",
    throughItemId: "item_shells_command",
    summary: "The session suite fails in TestRollbackOnFlushFailure: a failed flush still commits.",
  },
};

/** Two days of turns with their steps one after another: one failed, one was lost, one finished. */
export function visualRecordedTurns(): RuntimeAgentSessionSnapshot {
  const [prompt, read, command, edit, write, failed, denied, response] = structuredClone(
    RUNTIME_AGENT_SESSION_SNAPSHOTS["tool-shells"].items,
  ) as [Item, Item, Item, Item, Item, Item, Item, Item];
  if (command.body.type === "tool") command.body.effects = [UNCONFIRMED];
  if (denied.body.type === "tool") {
    denied.state = "canceled";
    denied.body.problem = { code: "tool_rejected", message: "tool_rejected", recovery: "review" };
    denied.body.result = [{ kind: "text", text: "tool call denied by user" }];
  }
  const turns = [
    recordTurn(
      "run_search",
      "2026-07-30T08:12:04.000Z",
      [
        {
          item: message(
            "user",
            "item_search_prompt",
            "Which tests cover a commit that fails halfway?\n\nList them with the line each one starts at.",
          ),
        },
        {
          item: tool(
            "item_search_grep",
            toolBody("grep", {
              arguments: {
                pattern: "func Test(Commit|Rollback)",
                path: "runtime/internal/session",
              },
              result: {
                complete: true,
                total: 2,
                hits: [
                  {
                    path: "runtime/internal/session/store_test.go",
                    lineNumber: 188,
                    snippet: "func TestCommitAtomicity(t *testing.T) {",
                  },
                  {
                    path: "runtime/internal/session/store_test.go",
                    lineNumber: 206,
                    snippet: "func TestRollbackOnFlushFailure(t *testing.T) {",
                  },
                ],
              },
            }),
          ),
          thinking: 2_140,
          working: 86,
        },
        {
          item: tool("item_search_read", {
            ...toolBody("read", {
              arguments: { path: "runtime/internal/session/store_test.go", start_line: 188 },
            }),
            result: [
              {
                kind: "excerpt",
                text: STORE_TESTS,
                content: {
                  ref: "content_store_test",
                  bytes: "184320",
                  mediaType: "text/plain; charset=utf-8",
                  purpose: "result",
                  sha256: "3".repeat(64),
                },
              },
            ],
          }),
          thinking: 1_720,
          working: 31,
        },
      ],
      {
        kind: "failed",
        unresolved: [],
        problem: {
          code: "provider_unavailable",
          message: "The model provider is overloaded. Try again later.",
          recovery: "wait",
          retryAfterMs: 30_000,
        },
      },
    ),
    recordTurn(
      "run_restarted",
      "2026-07-31T07:52:40.000Z",
      [{ item: message("user", "item_restarted_prompt", "Continue with the rollback test.") }],
      { kind: "lost", lossReason: "restart", unresolved: [] },
    ),
    recordTurn(
      "run_root",
      "2026-07-31T08:00:00.000Z",
      [
        { item: prompt },
        { item: read, thinking: 1_420, working: 42 },
        { item: command, thinking: 3_260, working: 8_400 },
        { item: COMPACTION, thinking: 3_480 },
        { item: edit, thinking: 9_870, working: 64 },
        { item: write, thinking: 2_610, working: 40 },
        { item: failed, thinking: 1_940, working: 120 },
        { item: denied, thinking: 4_180, working: 134_000 },
        { item: response, thinking: 6_090 },
      ],
      { kind: "completed", unresolved: [UNCONFIRMED] },
    ),
  ];
  return { runs: turns.map((turn) => turn.run), items: turns.flatMap((turn) => turn.items) };
}

/** Runtime calls the model before every step it decides, and once more when that call ends the Run. */
export function visualCalls({ runs, items }: RuntimeAgentSessionSnapshot): Invocation[] {
  return runs.flatMap((owner) => {
    const calls: Invocation[] = [];
    let ready = Date.parse(owner.createdAt);
    const call = (state: ModelInvocationState, end: number, origin = "conversation") => {
      const step = calls.length;
      const input = 11_840 + step * 2_350;
      calls.push({
        id: `model:${owner.id}:${step + 1}`,
        runId: owner.id,
        sessionId: owner.sessionId,
        historyId: owner.historyId,
        requested: owner.model,
        origin,
        state,
        startedAt: at(ready),
        endedAt: at(end),
        ...(state === "completed" && {
          firstOutputMs: origin === "conversation" ? 420 + step * 37 : undefined,
          usage: {
            input: String(input),
            output: String(142 + ((step * 83) % 400)),
            cacheRead: step ? String(input - 1_900) : undefined,
            completeness: "complete",
          },
        }),
      });
    };
    for (const item of items) {
      if (item.runId !== owner.id) continue;
      const created = Math.max(ready, Date.parse(item.createdAt));
      if (item.kind === "assistant" || item.kind === "tool") call("completed", created);
      if (item.kind === "compaction") call("completed", created, "independent");
      ready = Math.max(created, Date.parse(item.finishedAt ?? item.createdAt)) + 12;
    }
    if (owner.outcome?.kind === "failed") call("failed", ready + 640);
    if (owner.outcome?.kind === "lost") call("unknown", ready + 41_000);
    return calls;
  });
}

const ATTEMPT_STATES: Record<ModelInvocationState, AttemptState> = {
  started: "sent",
  completed: "succeeded",
  failed: "failed",
  unknown: "unknown",
};

// Runtime records exactly one provider attempt for a call.
const attemptOf = (call: Invocation): Attempt => ({
  id: `endpoint_${call.id}`,
  callId: call.id,
  index: 1,
  kind: "chat",
  actual: call.requested,
  caller: { kind: "runtime", id: "automatic" },
  endpoint: call.requested.provider,
  state: ATTEMPT_STATES[call.state],
  startedAt: at(Date.parse(call.startedAt) + 4),
  endedAt: call.endedAt,
  firstOutputMs: call.firstOutputMs,
  usage: call.usage && { ...call.usage, cost: { amount: "0.0214", currency: "USD" } },
  pricing: call.usage && "estimated",
  problem:
    call.state === "failed"
      ? { code: "provider_failed", message: "the provider call failed", recovery: "review" }
      : undefined,
});

// Naming a Session asks the provider outside of every Run.
const titleRequest = ({ id, createdAt, model }: Run): Attempt => ({
  id: "endpoint_title",
  callId: `title:${id}`,
  index: 1,
  kind: "chat",
  actual: { ...model, model: "gpt-5.6-luna" },
  caller: { kind: "runtime", id: "automatic" },
  endpoint: model.provider,
  state: "succeeded",
  startedAt: at(Date.parse(createdAt) + 60),
  endedAt: at(Date.parse(createdAt) + 780),
  usage: { input: "212", output: "9", completeness: "complete" },
});

export const visualAttempts = (snapshot: RuntimeAgentSessionSnapshot, callId: string) =>
  [...snapshot.runs.slice(0, 1).map(titleRequest), ...visualCalls(snapshot).map(attemptOf)].filter(
    (attempt) => attempt.callId === callId,
  );

/** What Runtime has added up for a Run once it finished. */
export function visualRunTotals(
  snapshot: RuntimeAgentSessionSnapshot,
  { id, createdAt, finishedAt, outcome }: Run,
): Pick<RunDetail, "activeMs" | "usage"> {
  if (!finishedAt || outcome?.kind === "lost")
    return { activeMs: "0", usage: { completeness: "unknown" } };
  const calls = visualCalls(snapshot).filter((call) => call.runId === id);
  const reported = calls.flatMap((call) => call.usage ?? []);
  const total = (field: "input" | "output" | "cacheRead") =>
    String(reported.reduce((sum, usage) => sum + Number(usage[field] ?? 0), 0));
  const waited = snapshot.items
    .filter(({ runId, body }) => runId === id && body.type === "tool" && body.decisions.length)
    .reduce(
      (sum, item) => sum + Date.parse(item.finishedAt ?? createdAt) - Date.parse(item.createdAt),
      0,
    );
  return {
    activeMs: String(Date.parse(finishedAt) - Date.parse(createdAt) - waited),
    usage: {
      input: total("input"),
      output: total("output"),
      cacheRead: total("cacheRead"),
      cost: { amount: (reported.length * 0.0214).toFixed(4), currency: "USD" },
      completeness: reported.length === calls.length ? "complete" : "partial",
    },
  };
}

const recorded = (
  kind: string,
  type: string,
  id: string,
  { sessionId, runId }: { sessionId: string; runId?: string },
  occurredAt: string,
): Omit<Trace, "summary"> => ({
  id: `${kind}:${id}`,
  kind,
  sessionId,
  runId,
  occurredAt,
  evidence: [{ type, id }],
  effects: [],
  annotations: [],
});

export function visualTrajectory(snapshot: RuntimeAgentSessionSnapshot): Trace[] {
  const awaited = new Set(snapshot.requests?.map((request) => request.itemId));
  const runs = snapshot.runs.map((owner) => ({
    ...recorded("run", "Run", owner.id, { ...owner, runId: owner.id }, owner.createdAt),
    summary: owner.status,
    effects: owner.outcome?.unresolved ?? [],
  }));
  const items = snapshot.items.flatMap((item): Trace[] => {
    const row = {
      ...recorded("item", "Item", item.id, item, item.createdAt),
      summary: `${item.kind} · ${item.state}`,
      itemId: item.id,
    };
    if (item.body.type !== "tool") return [row];
    row.effects = item.body.effects;
    if (awaited.has(item.id)) return [row];
    const attempt = (occurredAt: string, summary: string) => ({
      ...recorded("toolAttempt", "Item", item.id, item, occurredAt),
      id: `toolAttempt:${item.id}:${occurredAt}`,
      summary,
      itemId: item.id,
    });
    const started = item.body.decisions.at(-1)?.at ?? item.createdAt;
    if (item.state === "open") return [row, attempt(started, "started")];
    // The parent gives way while its subagent waits for an answer, then runs the call again.
    if (item.body.tool.name === "delegate_task")
      return [row, attempt(started, "incomplete"), attempt(item.finishedAt!, "completed")];
    return [row, attempt(started, "completed")];
  });
  const titles = snapshot.runs.slice(0, 1).map((owner) => {
    const attempt = titleRequest(owner);
    return {
      ...recorded(
        "attempt",
        "Attempt",
        attempt.id,
        { sessionId: owner.sessionId },
        attempt.startedAt,
      ),
      summary: `${attempt.actual.model} · ${attempt.state}`,
      callId: attempt.callId,
      attemptId: attempt.id,
    };
  });
  const calls = visualCalls(snapshot).flatMap((call) => {
    const attempt = attemptOf(call);
    return [
      {
        ...recorded("invocation", "Invocation", call.id, call, call.startedAt),
        summary: `${call.origin} · ${call.state}`,
        callId: call.id,
      },
      {
        ...recorded("attempt", "Attempt", attempt.id, call, attempt.startedAt),
        summary: `${attempt.actual.model} · ${attempt.state}`,
        callId: call.id,
        attemptId: attempt.id,
      },
    ];
  });
  return [...runs, ...items, ...calls, ...titles].sort(
    (a, b) => Date.parse(a.occurredAt) - Date.parse(b.occurredAt) || a.id.localeCompare(b.id),
  );
}
