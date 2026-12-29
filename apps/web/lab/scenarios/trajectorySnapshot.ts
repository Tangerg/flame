import type {
  Content,
  Item,
  ModelCall,
  ModelCallState,
  Outcome,
  Run,
  Trace,
} from "@flame/runtime-client/wire";
import {
  RUNTIME_AGENT_SESSION_SNAPSHOTS,
  message,
  run,
  toolBody,
  unanswered,
  type RuntimeAgentSessionSnapshot,
} from "./agentSessionSnapshots";
import { visualSummary } from "./usageSnapshot";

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
      "resolution" in item.body && item.body.resolution
        ? { ...item.body, resolution: { ...item.body.resolution, at: finishedAt } }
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

const COMPACTION: Item = {
  ...message("assistant", "item_compaction", ""),
  kind: "compaction",
  body: {
    type: "compaction",
    throughItemId: "item_shells_command",
    summary: "The session suite fails in TestRollbackOnFlushFailure: a failed flush still commits.",
  },
};

/** Two days of turns with their steps one after another: one failed, one was lost, one finished. */
export function visualRecordedTurns(): RuntimeAgentSessionSnapshot {
  const [prompt, read, command, edit, write, failed, denied, response] = structuredClone(
    RUNTIME_AGENT_SESSION_SNAPSHOTS["tool-shells"].items,
  ) as [Item, Item, Item, Item, Item, Item, Item, Item];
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
      [
        { item: message("user", "item_restarted_prompt", "Continue with the rollback test.") },
        {
          item: unanswered(
            "item_restarted_command",
            toolBody("shell", {
              arguments: {
                description: "Run the rollback test",
                command: "go test ./internal/session -run Rollback",
              },
            }),
          ),
          thinking: 1_860,
          working: 9_200,
        },
      ],
      { kind: "lost", lossReason: "unresolvedEffects" },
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
      { kind: "completed" },
    ),
  ];
  return { runs: turns.map((turn) => turn.run), items: turns.flatMap((turn) => turn.items) };
}

const answerRef = (itemId: string) => `modelCall.${itemId}`;

/** Runtime calls the model before every step it decides, and once more when that call ends the Run. */
export function visualCalls({ runs, items }: RuntimeAgentSessionSnapshot): ModelCall[] {
  const calls = runs.flatMap((owner) => {
    const made: ModelCall[] = [];
    let ready = Date.parse(owner.createdAt);
    const call = (state: ModelCallState, end: number, answer?: Item) => {
      const step = made.length;
      const input = 11_840 + step * 2_350;
      const use = answer?.kind === "compaction" ? "utility" : "interaction";
      made.push({
        id: `model:${owner.id}:${step + 1}`,
        runId: owner.id,
        sessionId: owner.sessionId,
        historyId: owner.historyId,
        kind: "chat",
        use,
        origin: "automatic",
        requested: owner.model,
        state,
        startedAt: at(ready),
        endedAt: at(end),
        ...(state === "failed" && { failure: "529 overloaded_error: Overloaded" }),
        ...(answer && {
          firstOutputMs: use === "interaction" ? 420 + step * 37 : undefined,
          tokens: {
            input: String(input),
            output: String(142 + ((step * 83) % 400)),
            cacheRead: step ? String(input - 1_900) : undefined,
          },
          cost: { amount: "0.0214", currency: "USD" },
          response: {
            ref: answerRef(answer.id),
            purpose: "result",
            mediaType: "application/json",
            bytes: "512",
            sha256: "5".repeat(64),
          },
        }),
      });
    };
    for (const item of items) {
      if (item.runId !== owner.id) continue;
      const created = Math.max(ready, Date.parse(item.createdAt));
      if (["assistant", "tool", "compaction"].includes(item.kind)) call("completed", created, item);
      ready = Math.max(created, Date.parse(item.finishedAt ?? item.createdAt)) + 12;
    }
    if (owner.outcome?.kind === "failed") call("failed", ready + 640);
    if (owner.outcome?.kind === "lost") call("unknown", ready + 41_000);
    return made;
  });
  return [...runs.slice(0, 1).map(titleCall), ...calls];
}

// Naming a Session calls a model outside of every Run.
const titleCall = ({ id, sessionId, historyId, createdAt, model }: Run): ModelCall => ({
  id: `title:${id}`,
  sessionId,
  historyId,
  kind: "chat",
  use: "utility",
  origin: "automatic",
  requested: { ...model, model: "gpt-5.6-luna" },
  state: "completed",
  startedAt: at(Date.parse(createdAt) + 60),
  endedAt: at(Date.parse(createdAt) + 780),
  tokens: { input: "212", output: "9" },
});

/** The text a call answered with. The tools it asked for are Items of their own. */
export function visualAnswer({ items }: RuntimeAgentSessionSnapshot, { ref }: Content) {
  const item = items.find(({ id }) => answerRef(id) === ref);
  if (!item) return;
  const { body } = item;
  const texts =
    body.type === "message"
      ? body.blocks.flatMap((block) => (block.kind === "text" ? block.text : []))
      : body.type === "compaction"
        ? [body.summary]
        : [];
  const parts = texts.map((text) => ({ kind: "text", text }));
  return new TextEncoder().encode(JSON.stringify({ message: { role: "assistant", parts } }));
}

/** What Runtime has added up for a Run. */
export function visualRunTotals(
  snapshot: RuntimeAgentSessionSnapshot,
  { id, createdAt, finishedAt, outcome }: Run,
): Pick<Run, "activeMs" | "usage"> {
  const usage = visualSummary(visualCalls(snapshot).filter(({ runId }) => runId === id));
  if (!finishedAt || outcome?.kind === "lost") return { activeMs: "0", usage };
  const waited = snapshot.items
    .filter(({ runId, body }) => runId === id && body.type === "tool" && body.resolution)
    .reduce(
      (sum, item) => sum + Date.parse(item.finishedAt ?? createdAt) - Date.parse(item.createdAt),
      0,
    );
  return {
    activeMs: String(Date.parse(finishedAt) - Date.parse(createdAt) - waited),
    usage,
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
  }));
  const items = snapshot.items.flatMap((item): Trace[] => {
    const row = {
      ...recorded("item", "Item", item.id, item, item.createdAt),
      summary: `${item.kind} · ${item.state}`,
      itemId: item.id,
      annotations:
        snapshot.annotations?.filter(
          (note) => note.target.type === "Item" && note.target.id === item.id,
        ) ?? [],
    };
    if (item.body.type !== "tool") return [row];
    row.effects = item.body.effects;
    if (awaited.has(item.id) || item.body.resolution?.decision === "deny") return [row];
    const attempt = (occurredAt: string, summary: string) => ({
      ...recorded("toolAttempt", "Item", item.id, item, occurredAt),
      id: `toolAttempt:${item.id}:${occurredAt}`,
      summary,
      itemId: item.id,
    });
    const started = item.body.resolution?.at ?? item.createdAt;
    if (item.state === "open") return [row, attempt(started, "started")];
    // The parent gives way while its subagent waits for an answer, then runs the call again.
    if (item.body.tool.name === "delegate_task") {
      return [row, attempt(started, "incomplete"), attempt(item.finishedAt!, "completed")];
    }
    return [row, attempt(started, "completed")];
  });
  const calls = visualCalls(snapshot).map((call) => ({
    ...recorded("modelCall", "ModelCall", call.id, call, call.startedAt),
    summary: `${call.requested.model} · ${call.state}`,
    callId: call.id,
  }));
  return [...runs, ...items, ...calls].sort(
    (a, b) => Date.parse(a.occurredAt) - Date.parse(b.occurredAt) || a.id.localeCompare(b.id),
  );
}
