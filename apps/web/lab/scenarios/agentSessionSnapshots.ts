import type {
  Annotation,
  Asker,
  Citation,
  Effect,
  FailureData,
  ToolID,
  Item,
  Run,
  Request,
  Field,
  Action,
  Plan,
  PreviewDelta,
  Resolution,
  ItemBody,
  PatchResult,
} from "@flame/runtime-client/wire";
import { isJSONObject } from "@frame/sdk/json";
import { runtimeRun } from "@/features/agent/adapters/runtimeAgentFacts";
import type { AgentSessionSnapshot } from "@/features/agent/application/runtimeGateway";
import { BUILTIN_TOOLS, type BuiltinToolName } from "@/foundation/protocolValues.generated";
import type { GoalReadModel } from "@/features/goal/application/goalReadModel";
import {
  VISUAL_COMPONENT_INSTALLATION,
  VISUAL_MEMORY_INSTALLATION,
  VISUAL_PLUGIN_DIGEST,
  VISUAL_WORKSPACE_ID,
} from "./agentFixtureFacts";
import { interactionText } from "@/features/agent/public/interactionInput";
import { choices, GENUI_REPORT } from "./genuiReport";
import { visualSummary } from "./usageSnapshot";
import WEB_PAGES from "./web-pages.json" with { type: "json" };
import type { VisualAgentState } from "./agentFixtureStates";

const pluginTool = (
  name: string,
  installationId: string = VISUAL_COMPONENT_INSTALLATION,
): ToolID => ({
  origin: "plugin",
  installationId,
  name,
  fingerprint: VISUAL_PLUGIN_DIGEST,
});

type FixtureTool = BuiltinToolName | ToolID;

const SESSION_ID = "ses_visual";
export const VISUAL_HISTORY_ID = "visual-history";
const SCOPE = { sessionId: SESSION_ID, historyId: VISUAL_HISTORY_ID };
const ROOT_RUN_ID = "run_root";
const CREATED_AT = "2026-07-31T08:00:00.000Z";
const ACTION: Action = { condition: "visual-condition" };

export interface RuntimeAgentSessionSnapshot {
  annotations?: Annotation[];
  projectSession?: { projectId: string; title: string };
  items: Item[];
  runs: Run[];
  requests?: Request[];
  earlierPage?: { cursor: string; items: Item[] };
  plan?: AgentSessionSnapshot["plan"];
  inputs?: AgentSessionSnapshot["inputs"];
}

// What a Run in this state allows, with the reasons that the Runtime gives.
function runActions(run: Omit<Run, "actions">): Run["actions"] {
  const refused = (reason: string, cancel: Action = { reason }) => ({
    steer: { reason },
    respond: { reason },
    cancel,
  });
  if (run.status === "finished") return refused("run_finished");
  if (run.stopping) return refused("run_stopping");
  if (run.recovering) return refused("session_busy", ACTION);
  if (run.parentRunId) return refused("invalid_params", ACTION);
  return run.status === "waiting"
    ? { steer: { reason: "run_waiting" }, respond: ACTION, cancel: ACTION }
    : { steer: ACTION, respond: { reason: "request_closed" }, cancel: ACTION };
}

export function run(status: Run["status"], patch: Partial<Run> = {}): Run {
  const run = {
    ...SCOPE,
    id: ROOT_RUN_ID,
    ordinal: "1",
    rootRunId: patch.id ?? ROOT_RUN_ID,
    createdAt: CREATED_AT,
    model: { provider: "openai", model: "gpt-5.6-sol" },
    stopping: false,
    recovering: false,
    usage: visualSummary([]),
    activeMs: "0",
    ...patch,
    status,
  };
  return { ...run, actions: runActions(run) };
}

function item(id: string, runId = ROOT_RUN_ID, createdAt = CREATED_AT) {
  return { ...SCOPE, id, runId, createdAt, revision: "1", ordinal: "0" };
}

/** What the Runtime says that a call acts on. */
export function callTarget({ origin, name }: ToolID, input: unknown): string | undefined {
  const fields: Record<string, string> = { shell: "command", read: "path", edit: "path" };
  const field = origin === "builtin" ? fields[name] : undefined;
  const target = field && isJSONObject(input) ? input[field] : undefined;
  return typeof target === "string" ? target : undefined;
}

/** Match the transcript distinction between literal blocks and structured results. */
export function toolBody(
  tool: FixtureTool,
  fields: {
    arguments: Record<string, unknown>;
    editedArguments?: Record<string, unknown>;
    result?: unknown;
    /** What the call answered when it failed. */
    failure?: string;
    resolution?: Resolution;
  },
): Extract<ItemBody, { type: "tool" }> {
  const identity: ToolID =
    typeof tool === "string"
      ? { origin: "builtin", name: tool, fingerprint: "2".repeat(64) }
      : tool;
  return {
    type: "tool",
    tool: identity,
    title: typeof tool === "string" ? BUILTIN_TOOLS[tool].title : undefined,
    target: callTarget(identity, fields.editedArguments ?? fields.arguments),
    arguments: fields.arguments,
    editedArguments: fields.editedArguments,
    ...(typeof fields.result === "string"
      ? { result: [{ kind: "text" as const, text: fields.result }] }
      : { structured: fields.result }),
    effects: [],
    childIds: [],
    resolution: fields.resolution,
    ...(fields.failure !== undefined && {
      result: [{ kind: "text", text: fields.failure }],
      problem: { code: "tool_failed", recovery: "review" },
    }),
    ...(fields.resolution?.decision === "deny" && {
      problem: { code: "tool_rejected", recovery: "review" },
    }),
  };
}

/** A call whose reply never came, so it may have taken effect. */
export function unanswered(id: string, body: ReturnType<typeof toolBody>): Item {
  const problem: FailureData = {
    code: "outcome_unknown",
    message: "the command did not stop in time",
    recovery: "review",
  };
  return {
    ...item(id),
    kind: "tool",
    state: "failed",
    finishedAt: CREATED_AT,
    body: {
      ...body,
      problem,
      effects: [{ id, tool: body.tool, title: body.title, target: body.target }],
    },
  };
}

export function message(
  kind: "assistant" | "user",
  id: string,
  text: string | string[],
  runId = ROOT_RUN_ID,
  phase: "commentary" | "final" = "final",
): Item {
  const blocks = (typeof text === "string" ? [text] : text).map((text) => ({
    kind: "text" as const,
    text,
  }));
  const body: ItemBody =
    kind === "user"
      ? {
          type: "message",
          blocks,
          delivery: {
            userItemId: id,
            origin: "opening",
            acceptedAt: CREATED_AT,
            sequence: "1",
            rootRunId: runId,
            disposition: "applied",
            observation: "included",
          },
        }
      : { type: "message", phase, blocks };
  return { ...item(id, runId), kind, body, state: "settled", finishedAt: CREATED_AT };
}

const NOTES_CITATIONS: Citation[] = [
  {
    source: { kind: "uri", value: "https://www.rfc-editor.org/rfc/rfc9110#section-9.2.2" },
    title: "RFC 9110 · Idempotent methods",
    quote:
      "A request method is considered idempotent if the intended effect on the server of multiple identical requests with that method is the same as the effect for a single such request.",
  },
  {
    source: { kind: "reference", value: "runtime/internal/domain/run/run.go" },
    title: "Run aggregate",
  },
  {
    source: {
      kind: "uri",
      value: "https://martinfowler.com/articles/patterns-of-distributed-systems/",
    },
    title: "Patterns of Distributed Systems",
    quote: "Persist every state change as a log entry before acknowledging it.",
  },
  { source: { kind: "reference", value: "Runtime recovery notes (draft)" } },
  {
    source: { kind: "reference", value: "docs/architecture/transactions.md" },
    title: "Transaction ownership",
    quote: "Application owns the transaction boundary; the framework never opens one.",
  },
  { source: { kind: "uri", value: "https://sqlite.org/wal.html" }, title: "Write-Ahead Logging" },
];

function cited(value: Item, citations: Citation[]): Item {
  const { body } = value;
  if (body.type !== "message") throw new Error("Only messages may carry citations");
  const links = citations.map(({ source, title }) =>
    source.kind === "uri"
      ? { kind: "link" as const, url: source.value, label: title ?? source.value }
      : { kind: "text" as const, text: title ?? source.value },
  );
  return { ...value, body: { ...body, blocks: [...body.blocks, ...links] } };
}

const PROMPT = message(
  "user",
  "item_prompt",
  "Review the Runtime boundary and keep application-owned atomicity out of the Agent Framework.",
);

const RESPONSE = message(
  "assistant",
  "item_response",
  "The boundary is clean: the framework exposes execution primitives, while the application owns persistence, idempotency, and transaction policy.",
);

const COMMENTARY_RESPONSE = message(
  "assistant",
  "item_response",
  "The boundary is clean: the framework exposes execution primitives, while the application owns persistence, idempotency, and transaction policy.",
  ROOT_RUN_ID,
  "commentary",
);

const RUNNING_RESPONSE: Item = {
  ...message(
    "assistant",
    "item_running_response",
    "I’m tracing the ownership boundary and verifying",
  ),
  state: "open",
  finishedAt: undefined,
};
const OPENING_RESPONSE: Item = {
  ...RUNNING_RESPONSE,
  body: { type: "message", phase: "final", blocks: [] },
};

const RUNNING_PLAN: NonNullable<AgentSessionSnapshot["plan"]> = {
  version: "visual-3",
  steps: [
    { id: "step_boundary", description: "Verify boundary ownership", status: "completed" },
    { id: "step_visual", description: "Review visual evidence", status: "in_progress" },
    { id: "step_gates", description: "Run quality gates", status: "pending" },
  ],
};

const LONG_PLAN: NonNullable<AgentSessionSnapshot["plan"]> = {
  version: "visual-12",
  steps: [
    "Read the Session store and list every caller that commits records",
    "Reproduce the lost record with two clients writing at once",
    "Trace the flush that runs before the idempotency check",
    "Move the check ahead of the flush and keep both in one transaction",
    "Return the first receipt when a key repeats",
    "Refuse a repeated key that carries different records",
    "Cover the restart between commit and receipt",
    "Compare the write latency with the numbers recorded before the change",
    "Migrate the CLI and Web clients that generated their own keys, then remove the helper they shared",
    "Delete the retry that hid the original failure",
    "Update the protocol guide",
    "Run the Runtime acceptance suite",
    "Review the diff for leftovers",
  ].map((description, index) => ({
    id: `step_${index + 1}`,
    description,
    status: index < 8 ? "completed" : index === 8 ? "in_progress" : "pending",
  })),
};

const RUNNING_SET_PLAN: Item = {
  ...item("item_running_set_plan", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.012Z",
  body: toolBody("set_plan", {
    arguments: { steps: RUNNING_PLAN.steps },
    result: [
      "Plan revision 3:",
      ...RUNNING_PLAN.steps.map(
        ({ id, description, status }, index) =>
          `${index + 1}. [${status}] ${description} (id: ${id})`,
      ),
    ].join("\n"),
  }),
};

const READ_STORE_RESULT = {
  content: [
    "package session",
    "",
    "func (s *Store) Commit(ctx context.Context, session *Session, records []Record, opts CommitOptions) (Receipt, error) {",
    "\tif err := s.flushLocked(); err != nil {",
    '\t\treturn Receipt{}, fmt.Errorf("commit: %w", err)',
    "\t}",
  ].join("\n"),
  start_line: 1,
  end_line: 6,
  total_lines: 6,
};

const RUNNING_READ: Item = {
  ...item("item_running_read", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.036Z",
  body: toolBody("read", {
    arguments: {
      path: "/Users/visual/scope/runtime/internal/session/atomicity_and_idempotency.go",
    },
    result: READ_STORE_RESULT,
  }),
};

const RUNNING_TOOL = {
  ...item("item_running_tool", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "open",
  body: toolBody("grep", {
    arguments: {
      pattern: "idempotency|atomicity",
      path: "runtime",
    },
  }),
} satisfies Item;

function settledTool(
  id: string,
  tool: FixtureTool,
  args: Record<string, unknown>,
  result: unknown,
): Item {
  return {
    ...item(id, ROOT_RUN_ID, CREATED_AT),
    kind: "tool",
    state: "settled",
    finishedAt: "2026-07-31T08:00:00.120Z",
    body: toolBody(tool, { arguments: args, result }),
  };
}

const GLOB_CALL = settledTool(
  "item_search_glob",
  "glob",
  { pattern: "runtime/**/*_test.go", max_results: 3 },
  {
    total: 8,
    complete: true,
    hits: [
      { path: "runtime/internal/session/store_test.go" },
      { path: "runtime/internal/session/atomicity_test.go" },
      { path: "runtime/internal/run/segment_test.go" },
    ],
  },
);

const PARTIAL_SEARCH = settledTool(
  "item_search_partial",
  "grep",
  { pattern: "CommitAfterCrash", path: "runtime", scan_all: true },
  {
    total: 0,
    complete: false,
    hits: [],
    coverage: { scannedFiles: 2, skippedFiles: 1, remainingPaths: 0, sourceBytes: 46 },
  },
);

const LITERAL_RECEIPT = settledTool(
  "item_search_receipt",
  { origin: "mcp", server: "journal", name: "lookup", fingerprint: "3".repeat(64) },
  { query: "commit" },
  '{  "entry": "created", "id": 42 }',
);

const MEMORY_CALL = settledTool(
  "item_search_memory",
  pluginTool("memory_search"),
  { query: "compaction cutpoint" },
  [
    "1. The compaction cutpoint is chosen by the Runtime, never by the client.",
    "2. A steer arriving during compaction is queued, not dropped.",
  ].join("\n"),
);

const TOOL_SEARCH_CALL = settledTool(
  "item_search_tools",
  "search_tools",
  { names: ["schedules_list", "schedules_create"] },
  {
    names: ["schedules_list", "schedules_create"],
    message: [
      "Available on the next step:",
      "  - schedules_list: List scheduled tasks with their instructions, timing and next run.",
      "  - schedules_create: Schedule a recurring task that starts a new agent session on each run.",
    ].join("\n"),
  },
);

const WEB_SEARCH_CALL = settledTool(
  "item_remote_web_search",
  pluginTool("web_search"),
  { query: "sqlite wal checkpoint starvation" },
  {
    query: "sqlite wal checkpoint starvation",
    results: [
      {
        url: "https://www.sqlite.org/wal.html",
        title: "Write-Ahead Logging",
        snippet: "A checkpoint runs automatically when the WAL passes a threshold.",
        source: "Recorded author · 保留",
        published_time: "2026-07-30T09:30:00Z",
        favicon_url: "https://example.test/recorded-favicon.png",
      },
      {
        url: "https://sqlite.org/forum/forumpost/2c7b9f",
        title: "WAL grows without bound under a long reader",
        snippet: "A reader open across the checkpoint keeps frames alive.",
      },
    ],
  },
);

function capturedWebPage(index: number) {
  const page = WEB_PAGES[index];
  if (page === undefined) throw new Error(`no captured Web page recorded at index ${index}`);
  return page;
}

const WEB_PAGE_FIRST = capturedWebPage(0);
const WEB_PAGE_MIDDLE = capturedWebPage(1);
const WEB_PAGE_FINAL = capturedWebPage(2);

const WEB_FETCH_CALL = settledTool(
  "item_remote_web_fetch",
  pluginTool("web_fetch"),
  { url: WEB_PAGE_FIRST.url, format: "markdown" },
  WEB_PAGE_FIRST,
);

const WEB_BROWSE_MIDDLE_CALL = settledTool(
  "item_remote_web_browse_middle",
  pluginTool("web_read_page"),
  { snapshot_id: WEB_PAGE_FIRST.snapshot_id, offset: 8192, limit: 128 },
  WEB_PAGE_MIDDLE,
);

const WEB_BROWSE_FINAL_CALL = settledTool(
  "item_remote_web_browse_final",
  pluginTool("web_read_page"),
  { snapshot_id: WEB_PAGE_FIRST.snapshot_id, offset: 8320, limit: 8192 },
  WEB_PAGE_FINAL,
);

const HTTP_CALL = settledTool(
  "item_remote_http",
  pluginTool("web_request"),
  { method: "GET", url: "http://127.0.0.1:17171/health/ready" },
  {
    status: 200,
    duration: "12ms",
    truncated: false,
    headers: {
      "content-type": [{ encoding: "utf8", data: "text/plain" }],
      "cache-control": [{ encoding: "utf8", data: "no-store" }],
      "x-proof": [{ encoding: "utf8", data: "header" }],
    },
    body: { encoding: "utf8", data: 'x-proof: body\n{"ready":true,"database":"open"}' },
  },
);

const SCHEDULES_CALL = settledTool(
  "item_remote_schedules",
  pluginTool("schedules_list"),
  {},
  {
    rows: [
      {
        id: "sch_nightly",
        title: "Nightly conformance sweep",
        cron: "0 3 * * *",
        instructions: "Run the conformance gates and post the digest.",
        revision: 4,
        time_zone: "UTC",
        cwd: "",
        model_selection: { provider: "", model: "", reasoning_effort: "" },
        created_at: "2026-07-01T10:15:21.634Z",
        next_run_at: "2026-08-01T03:00:00Z",
        latest_run: {
          session_id: SESSION_ID,
          run_id: "run_20260731",
          fired_at: "2026-07-31T03:00:00Z",
        },
      },
      {
        id: "sch_weekly",
        title: "Weekly dependency audit",
        cron: "0 9 * * 1",
        instructions: "Check for released framework versions.",
        revision: 2,
        time_zone: "UTC",
        cwd: "",
        model_selection: { provider: "", model: "", reasoning_effort: "" },
        created_at: "2026-06-01T09:00:13.217Z",
        latest_run: {
          session_id: SESSION_ID,
          run_id: "run_20260727",
          fired_at: "2026-07-27T09:00:00Z",
        },
      },
    ],
    next_cursor: "",
  },
);

const LIST_SKILLS_CALL = settledTool(
  "item_agentic_list_skills",
  "list_skills",
  {},
  {
    skills: [
      {
        name: "review-diff",
        description: "Read a change the way a reviewer does, worst risk first.",
      },
      {
        name: "trace-flaky-test",
        description: "Find the shared state behind a test that passes alone.",
      },
    ],
    next_cursor: {
      offset: 2,
      snapshot: "861f411f0c0bf55ee4fe9596dc8e23ea96dd61243d2cb09e26191ed32cf3fee3",
    },
  },
);

const LOAD_SKILL_CALL = settledTool(
  "item_agentic_load_skill",
  "load_skill",
  { name: "review-diff" },
  {
    content:
      "Start from the riskiest hunk, not the first one.\nName the invariant the change could break, then look for the test that would catch it.\nA diff with no test change is a claim that nothing observable changed. Check it.",
    next_cursor: {
      offset: 216,
      snapshot: "a83a887aee84d11218a8dbfc69e4f1a35325ba7ccffaa894284945f0363bfd5e",
    },
  },
);

const SKILL_PAGE_CALLS = [
  settledTool(
    "item_skill_page_1",
    "load_skill",
    { name: "review-diff" },
    {
      content:
        "Start from the riskiest hunk, not the first one.\nName the invariant the change could break, then look for the test that would catch it",
      next_cursor: {
        offset: 134,
        snapshot: "4b8c42fdc788c551938ea8f286970c3cad4d181330cbf0940d5d19550de01bac",
      },
    },
  ),
  settledTool(
    "item_skill_page_2",
    "load_skill",
    {
      name: "review-diff",
      cursor: {
        offset: 134,
        snapshot: "4b8c42fdc788c551938ea8f286970c3cad4d181330cbf0940d5d19550de01bac",
      },
    },
    {
      content:
        ".\nA diff with no test change is a claim that nothing observable changed. Check it.\nRead checklist.md before completing the review.\nK",
      next_cursor: {
        offset: 266,
        snapshot: "4b8c42fdc788c551938ea8f286970c3cad4d181330cbf0940d5d19550de01bac",
      },
    },
  ),
  settledTool(
    "item_skill_page_3",
    "load_skill",
    {
      name: "review-diff",
      cursor: {
        offset: 266,
        snapshot: "4b8c42fdc788c551938ea8f286970c3cad4d181330cbf0940d5d19550de01bac",
      },
    },
    {
      content:
        "eep each recorded page separate from the next one.\nDescribe the evidence you can actually inspect, including 空白行 and original indentation.\n",
    },
  ),
];

const SKILL_RESOURCE_CONTINUED_CALL = settledTool(
  "item_skill_resource_continued",
  "read_skill_resource",
  {
    name: "review-diff",
    path: "checklist.md",
    cursor: {
      offset: 81,
      snapshot: "6b31fb380eb6623db513d35a97e10b89d97185e1b53aef3449e684c63b1c960c",
    },
  },
  { content: "\n- Confirm the captured output before proceeding.\n" },
);

const ENTER_PLAN_CALL = settledTool(
  "item_agentic_enter_plan",
  "enter_plan_mode",
  {},
  "Planning only from here: no edits until the plan is accepted.",
);

const GET_GOAL_CALL = settledTool(
  "item_agentic_goal",
  "get_goal",
  {},
  {
    goal: {
      objective: "Keep application-owned atomicity out of the Agent Framework.",
      status: "active",
    },
  },
);

const REPORT_GOAL_CALL = settledTool(
  "item_agentic_report_goal",
  "report_goal_outcome",
  { outcome: "achieved" },
  "Goal achieved: the boundary holds.",
);

const READ_SHELL_CALL = settledTool(
  "item_agentic_read_shell",
  "read_shell_output",
  { shell_id: "sh_01" },
  {
    exitCode: 0,
    output: [
      "waiting for the build to settle",
      "ok  \tgithub.com/Tangerg/flame/runtime/internal/run\t2.104s",
    ].join("\n"),
  },
);

const LSP_CALL = settledTool(
  "item_agentic_lsp",
  pluginTool("codeintel_lsp"),
  { operation: "references", path: "runtime/internal/session/store.go", line: 214, character: 6 },
  [
    "runtime/internal/session/store.go:214:6",
    "runtime/internal/session/atomicity.go:88:14",
    "runtime/internal/run/segment.go:41:9",
  ].join("\n"),
);

const WORKSPACE_INSPECTION_CALL = settledTool(
  "item_agentic_inspect_workspace",
  pluginTool("inspect_workspace"),
  {
    workspace: {
      root: `/Users/visual/Flame workspaces/${"application-boundary-".repeat(12)}review`,
      include: ["runtime/internal/session/**", "apps/web/src/**"],
    },
    checks: ["ownership", "dependency-direction"],
    notes: "Keep <component> tags and source paths as literal text.",
  },
  {
    summary: { status: "reviewed", files: 24 },
    files: Array.from({ length: 24 }, (_, index) => ({
      path: `runtime/internal/session/state_${index + 1}.go`,
      status: "reviewed",
    })),
  },
);

const PROPOSE_SKILL_CALL = settledTool(
  "item_last_propose_skill",
  "propose_skill",
  { name: "trace-flaky-test" },
  "Proposed trace-flaky-test for review. It will not load until someone approves it.",
);

const SKILL_RESOURCE_CALL = settledTool(
  "item_last_skill_resource",
  "read_skill_resource",
  { name: "review-diff", path: "checklist.md" },
  {
    content: [
      "- Riskiest hunk first.",
      "- Name the invariant.",
      "- Find the test that would catch it.",
    ].join("\n"),
    next_cursor: {
      offset: 81,
      snapshot: "6b31fb380eb6623db513d35a97e10b89d97185e1b53aef3449e684c63b1c960c",
    },
  },
);

const READ_TOOL_RESULT_CALL = settledTool(
  "item_last_read_tool_result",
  "read_tool_result",
  { result_id: "BLOB234" },
  [
    "[tool result BLOB234 — 66 bytes total, showing bytes 0–66]",
    "ok  \tgithub.com/Tangerg/flame/runtime/internal/session\t8.412s",
    "FAIL",
  ].join("\n"),
);

const STOP_SHELL_CALL = settledTool(
  "item_last_stop_shell",
  "stop_shell",
  { shell_id: "sh_01" },
  "Stopped sh_01 after 2.1s.",
);

const ASK_USER_CALL = settledTool(
  "item_last_ask_user",
  "ask_user",
  { questions: [{ question: "Which gate should run next?", header: "Next gate" }] },
  "Race detector",
);

const SHELL_READ: Item = {
  ...item("item_shells_read", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.042Z",
  body: toolBody("read", {
    arguments: { path: "runtime/internal/session/store.go" },
    result: READ_STORE_RESULT,
  }),
};

const SHELL_COMMAND: Item = {
  ...item("item_shells_command", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:08.400Z",
  body: toolBody("shell", {
    arguments: {
      description: "Run the session suite",
      command: "go test ./internal/session/...",
    },
    result: {
      exitCode: 1,
      output: [
        "\u001b[1m=== RUN   TestCommitAtomicity\u001b[0m",
        "\u001b[32m--- PASS: TestCommitAtomicity (0.01s)\u001b[0m",
        "=== RUN   TestCommitIdempotency",
        "\u001b[32m--- PASS: TestCommitIdempotency (0.00s)\u001b[0m",
        "=== RUN   TestRollbackOnFlushFailure",
        "    store_test.go:214: expected rollback, got commit",
        "\u001b[31m--- FAIL: TestRollbackOnFlushFailure (0.02s)\u001b[0m",
        "\u001b[33mwarning: 1 test skipped\u001b[0m",
        "\u001b[31mFAIL\u001b[0m\tgithub.com/Tangerg/flame/runtime/internal/session\t8.412s",
        "FAIL",
      ].join("\n"),
    },
  }),
};

const PATCH_NEW_FILE: Item = {
  ...item("item_shells_write", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.040Z",
  body: toolBody("apply_patch", {
    arguments: {
      patch:
        "--- /dev/null\n+++ b/runtime/internal/session/atomicity.md\n@@ -0,0 +1,3 @@\n+# Atomicity\n+\n+Commit the receipt and the session together.\n",
    },
    result: {
      changes: [{ path: "runtime/internal/session/atomicity.md", status: "added", hunks: 1 }],
    } satisfies PatchResult,
  }),
};

const SHELL_FAILED: Item = {
  ...item("item_shells_failed", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "failed",
  finishedAt: "2026-07-31T08:00:00.120Z",
  body: toolBody("apply_patch", {
    arguments: {
      patch:
        "--- a/runtime/internal/session/store.go\n+++ b/runtime/internal/session/store.go\n@@ -4 +4 @@\n-\treturn s.flush(ctx)\n+\treturn s.commit(ctx)\n",
    },
    failure: "store.go changed on disk after it was read.",
  }),
};

const previewPath =
  "/Users/visual/scope/apps/web/src/features/chat/tools/application/specialisedPreviewProjections.ts";
const SHELL_PATCH: Item = {
  ...item("item_shells_edit", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.064Z",
  body: toolBody("apply_patch", {
    arguments: {
      patch: [
        `diff --git a/${previewPath} b/${previewPath}`,
        `--- a/${previewPath}`,
        `+++ b/${previewPath}`,
        "@@ -12 +12,2 @@",
        "-return result;",
        "+if (!result) return [];",
        "+return result.files;",
        "diff --git a/runtime/internal/session/store_atomicity.go b/runtime/internal/session/atomicity_and_idempotency.go",
        "similarity index 100%",
        "rename from runtime/internal/session/store_atomicity.go",
        "rename to runtime/internal/session/atomicity_and_idempotency.go",
        "diff --git a/runtime/internal/session/legacy_store_shim.go b/runtime/internal/session/legacy_store_shim.go",
        "deleted file mode 100644",
        "--- a/runtime/internal/session/legacy_store_shim.go",
        "+++ /dev/null",
        "@@ -1,3 +0,0 @@",
        "-package session",
        "-",
        "-type LegacyStore = Store",
        "",
      ].join("\n"),
    },
    result: {
      changes: [
        { path: previewPath, status: "modified", hunks: 1 },
        {
          path: "runtime/internal/session/atomicity_and_idempotency.go",
          status: "moved",
          from: "runtime/internal/session/store_atomicity.go",
          hunks: 0,
        },
        {
          path: "runtime/internal/session/legacy_store_shim.go",
          status: "deleted",
          hunks: 1,
        },
      ],
    } satisfies PatchResult,
  }),
};

const SHELL_DENIED: Item = {
  ...item("item_shells_denied", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "canceled",
  finishedAt: "2026-07-31T08:00:00.015Z",
  body: toolBody("apply_patch", {
    arguments: {
      patch:
        "--- /dev/null\n+++ b/migrations/receipts.sql\n@@ -0,0 +1 @@\n+CREATE INDEX receipts_session ON receipts (session_id);\n",
    },
    resolution: {
      at: "2026-07-31T08:00:00.015Z",
      decision: "deny",
      reason: "Keep the migration out of this change.",
      resolvedBy: "owner",
    },
  }),
};

const WAVE_READ: Item = {
  ...item("item_w_read", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.031Z",
  body: toolBody("read", {
    arguments: { path: "runtime/internal/session/store.go" },
    result: READ_STORE_RESULT,
  }),
};

const WAVE_GREP: Item = {
  ...item("item_w_grep", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.088Z",
  body: toolBody("grep", {
    arguments: { pattern: "RunInTx", path: "runtime" },
    result: {
      total: 2,
      complete: true,
      hits: [
        {
          path: "runtime/internal/session/store.go",
          lineNumber: 88,
          snippet: "func (s *Store) RunInTx(ctx context.Context) error {",
        },
        {
          path: "runtime/internal/run/segment.go",
          lineNumber: 143,
          snippet: "\treturn s.store.RunInTx(ctx)",
        },
      ],
    },
  }),
};

const WAVE_ANSWER_ONE = message(
  "assistant",
  "item_w_answer_1",
  "The transaction seam is `RunInTx`, and every store call already goes through it.",
  ROOT_RUN_ID,
  "commentary",
);

const WAVE_PATCH: Item = {
  ...item("item_w_edit", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "settled",
  finishedAt: "2026-07-31T08:00:00.057Z",
  body: toolBody("apply_patch", {
    arguments: {
      patch: [
        "--- a/runtime/internal/session/store.go",
        "+++ b/runtime/internal/session/store.go",
        "@@ -28 +28 @@",
        "-\treturn s.flush(ctx)",
        "+\treturn s.RunInTx(ctx, s.flush)",
        "--- a/runtime/internal/session/store_test.go",
        "+++ b/runtime/internal/session/store_test.go",
        "@@ -19 +19,2 @@",
        "-\trequire.NoError(t, err)",
        "+\trequire.ErrorIs(t, err, errFlush)",
        "+\trequire.Empty(t, s.receipts)",
        "",
      ].join("\n"),
    },
    result: {
      changes: [
        { path: "runtime/internal/session/store.go", status: "modified", hunks: 1 },
        { path: "runtime/internal/session/store_test.go", status: "modified", hunks: 1 },
      ],
    } satisfies PatchResult,
  }),
};

const WAVE_ANSWER_TWO = message(
  "assistant",
  "item_w_answer_2",
  "Done — the write now rolls back with the transaction.",
  ROOT_RUN_ID,
  "commentary",
);

const WAVE_LIVE_TOOL: Item = {
  ...item("item_w_live", ROOT_RUN_ID, CREATED_AT),
  kind: "tool",
  state: "open",
  body: toolBody("shell", {
    arguments: {
      description: "Run the session suite",
      command: "go test ./internal/session/...",
    },
  }),
};

export type VisualUpdate = { delta: PreviewDelta } | { items: Item[]; run?: Run };

function preview(itemId: string, runId: string, offset: number, text: string): VisualUpdate {
  return {
    delta: {
      previewId: "preview_" + itemId,
      itemId,
      runId,
      channel: "text",
      offset: String(offset),
      text,
    },
  };
}

/** Project the same settled search whether the open call arrived in the snapshot or the stream. */
export function evidenceTimeline(searchArrivesLater: boolean) {
  if (RUNNING_TOOL.body.type !== "tool") throw new Error("missing visual search");
  const search: Item = {
    ...RUNNING_TOOL,
    state: "settled",
    finishedAt: CREATED_AT,
    body: {
      ...RUNNING_TOOL.body,
      resultRef: undefined,
      structured: { total: 0, complete: true, hits: [] },
    },
  };
  const answer = "The recorded source confirms where the session store commits.";
  const reply = message("assistant", OPENING_RESPONSE.id, answer);
  const updates: VisualUpdate[] = [];
  if (searchArrivesLater) updates.push({ items: [RUNNING_TOOL] });
  updates.push({ items: [search] }, preview(reply.id, reply.runId, 0, answer), {
    items: [reply],
    run: run("finished", {
      finishedAt: CREATED_AT,
      outcome: { kind: "completed" },
    }),
  });
  return {
    initial: [RUNNING_READ, ...(searchArrivesLater ? [] : [RUNNING_TOOL])],
    updates,
  };
}

const NEXT_RUN_ID = "run_next";

const NEXT_CREATED_AT = "2026-07-31T08:01:00.000Z";

const STREAMED_REPLY_MARKDOWN = [
  "## Restart path",
  "",
  "先**重放已接受的命令**，再检查 `session.ID` 和事件游标。",
  "",
  "The restart path replays accepted commands before it reopens the stream.[^replay] Each phase keeps its durable fact with the owner that advances it.",
  "",
  "| Phase | Owner | Evidence |",
  "|---|---|---|",
  "| Replay | Runtime | Accepted command log |",
  "| Reconcile | Application | Run receipts |",
  "| Publish | Delivery | Event cursor |",
  "| Resume | Client | Session snapshot |",
  "",
  "```go",
  "func (r *Recovery) Resume(ctx context.Context, session SessionID) error {",
  "\tcommands, err := r.commands.Accepted(ctx, session)",
  "\tif err != nil {",
  '\t\treturn fmt.Errorf("read accepted commands for %s: %w", session, err)',
  "\t}",
  "\tfor _, command := range commands {",
  "\t\tif err := r.replay(ctx, command); err != nil {",
  '\t\t\treturn fmt.Errorf("replay %s: %w", command.ID, err)',
  "\t\t}",
  "\t}",
  "\treceipts, err := r.runs.Reconcile(ctx, session)",
  "\tif err != nil {",
  '\t\treturn fmt.Errorf("reconcile runs: %w", err)',
  "\t}",
  "\tfor _, receipt := range receipts {",
  "\t\tif receipt.Outcome == OutcomeLost {",
  '\t\t\tr.log.Warn("run lost during restart", "run", receipt.RunID, "segment", receipt.SegmentID, "reason", receipt.Reason)',
  "\t\t}",
  "\t}",
  "\tcursor, err := r.delivery.Publish(ctx, session, receipts)",
  "\tif err != nil {",
  '\t\treturn fmt.Errorf("publish receipts: %w", err)',
  "\t}",
  "\treturn r.clients.Resume(ctx, session, cursor)",
  "}",
  "```",
  "",
  "```mermaid",
  "graph LR",
  "  Replay --> Reconcile --> Publish --> Resume",
  "```",
  "",
  "After the stream reopens, the client reads one snapshot and continues from its cursor.[^cursor] A lost Run keeps its receipt, so the conversation can say what stopped instead of guessing.",
  "",
  "[^replay]: Replay reads the accepted command log, not the event stream.",
  "[^cursor]: The cursor belongs to the delivery endpoint that published it.",
].join("\n");

// Runtime classifies the text as commentary or a final answer only on completion.
function streamedMessage(
  id: string,
  runId: string,
  phase: "commentary" | "final",
  createdAt: string,
  finished?: Run,
  markdown = STREAMED_REPLY_MARKDOWN,
) {
  const updates: VisualUpdate[] = [];
  const sizes = [4, 2, 5, 84, 12, 37];
  const encoder = new TextEncoder();
  let bytes = 0;
  const points = Array.from(markdown);
  for (let offset = 0; offset < points.length;) {
    const length = sizes[updates.length % sizes.length]!;
    const text = points.slice(offset, offset + length).join("");
    updates.push(preview(id, runId, bytes, text));
    bytes += encoder.encode(text).length;
    offset += length;
  }
  updates.push({
    items: [
      {
        ...message("assistant", id, markdown, runId, phase),
        createdAt,
        finishedAt: finished?.finishedAt ?? createdAt,
      },
    ],
    run: finished,
  });
  return updates;
}

const SHUTTLE_TABLE = [
  "<table>",
  '<tr><th>Shift</th><th>Stop</th><th style="text-align:right">Distance (m)</th></tr>',
  '<tr><td>Morning</td><td>Pine Grove</td><td style="text-align:right">580</td></tr>',
  '<tr><td>Evening</td><td>Pine Grove</td><td style="text-align:right">1200</td></tr>',
  "</table>",
].join("\n");

function streamedReply(state: VisualAgentState): [question: string, reply: string] {
  switch (state) {
    case "numeric-tables":
      return ["只显示前四天的逐小时客流。", hourlyCounts(4)];
    case "table-reading":
      return [
        "Compare both shuttles, then show the source.",
        [SHUTTLE_TABLE, "", "```html", SHUTTLE_TABLE, "```"].join("\n"),
      ];
    case "genui-report":
      return ["Present the review for a second delivery.", GENUI_REPORT];
    default:
      return [
        "Now sketch the restart path, with the code and the order of owners.",
        STREAMED_REPLY_MARKDOWN,
      ];
  }
}

export function streamedReplyTimeline(state: VisualAgentState) {
  const [question, reply] = streamedReply(state);
  const basis = { id: NEXT_RUN_ID, createdAt: NEXT_CREATED_AT };
  const finished = run("finished", {
    ...basis,
    finishedAt: "2026-07-31T08:01:20.000Z",
    outcome: { kind: "completed" },
  });
  return {
    before: {
      runs: [run("running", basis)],
      items: [message("user", "item_next_prompt", question, NEXT_RUN_ID)],
    },
    updates: streamedMessage(
      "item_next_reply",
      NEXT_RUN_ID,
      "final",
      NEXT_CREATED_AT,
      finished,
      reply,
    ),
  };
}

export function streamedNarrationTimeline() {
  return {
    before: { runs: [], items: [] },
    updates: streamedMessage(
      "item_root_narration",
      ROOT_RUN_ID,
      "commentary",
      "2026-07-31T08:00:30.000Z",
    ),
  };
}

export const LONG_RESPONSE_MARKDOWN = [
  "## Architecture review",
  "",
  "The consumer owns persistence policy and transaction scope. The Agent Framework remains reusable because it exposes execution capability without importing application records.",
  "",
  "The implementation is in runtime/internal/session/store.go:4. Inspect the source, then return to this reading position.",
  "",
  "- keep Run and Item protocol facts at the application boundary;",
  "- keep framework identities opaque;",
  "- project durable state atomically before publishing it;",
  "- reject compatibility aliases during development.",
  "",
  "| Operation | Response fields |",
  "|---|---|",
  "| `runs.start` | `runId`, `userItemId`, `delivery` |",
  "| `sessions.snapshot` | `info`, `items`, `requests` |",
  "",
  "![Inline architecture](data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNDAgOTYiIHdpZHRoPSIyNDAiIGhlaWdodD0iOTYiPjxyZWN0IHdpZHRoPSIyNDAiIGhlaWdodD0iOTYiIHJ4PSIxNiIgZmlsbD0iI2U4ZWVmYyIvPjxjaXJjbGUgY3g9IjEyMCIgY3k9IjQ4IiByPSIyMiIgZmlsbD0iIzM1NzRmMCIvPjwvc3ZnPg==) ![Inline detail](data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNDAgOTYiIHdpZHRoPSIyNDAiIGhlaWdodD0iOTYiPjxyZWN0IHdpZHRoPSIyNDAiIGhlaWdodD0iOTYiIHJ4PSIxNiIgZmlsbD0iI2U4ZWVmYyIvPjxjaXJjbGUgY3g9IjEyMCIgY3k9IjQ4IiByPSIyMiIgZmlsbD0iIzM1NzRmMCIvPjwvc3ZnPg==)",
  "",
  "![Tracking pixel](https://tracker.example/pixel.png)",
  "",
  "```go",
  "type Executor interface {",
  "    Execute(context.Context, Request) (Result, error)",
  "}",
  "```",
  "",
  "```",
  "npm run check",
  "```",
  "",
  "```html",
  '<!doctype html><html><body><script>parent.postMessage("ran", "*")</script></body></html>',
  "```",
  "",
  "```mermaid",
  "graph LR",
  "  Runtime --> Desktop",
  "  Desktop --> Frontend",
  "```",
  "",
  "```svg",
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 96" width="240" height="96">',
  '  <rect width="240" height="96" rx="16" fill="#e8eefc"/>',
  '  <path d="M28 48h72m40 0h72" stroke="#3574f0" stroke-width="8" stroke-linecap="round"/>',
  '  <circle cx="120" cy="48" r="22" fill="#3574f0"/>',
  "</svg>",
  "```",
  "",
  "### Where the boundary is enforced",
  "",
  "A deliberately long final paragraph verifies wrapping, reading measure, CJK fallback（中文混排）, inline code such as `expectedRuntimeProjectionRevisionIdentifierWithoutSoftBreaksAcrossTheCompleteCodexReadingMeasureAndEveryContinuationBoundary`, and uninterrupted vertical rhythm without inventing a fixture-only message shape.",
  "",
  "### اتجاه القائمة",
  "",
  "- المرحلة الأولى",
  "- المرحلة الثانية",
  "",
  "### Structural primitives",
  "",
  "> Ownership stays with the application boundary.",
  "",
  "1. [x] Preserve the durable fact",
  "",
  "   Keep the follow-up explanation aligned with the task body, not beneath the checkbox.",
  "2. [ ] Verify the projected view",
  "",
  "- Primary marker",
  "    - Nested marker",
  "        - Deep marker",
  "",
  "---",
  "",
  "The structure settles back into prose.",
  "",
  "### 中文长回答",
  "",
  "这次调整从阅读体验出发：标题负责划分层级，段落负责组织一个完整的观点。正文、列表和工具输出沿用同一条内容边界，让视线可以自然地向下移动，不必反复寻找下一段从哪里开始。",
  "",
  "代码片段如 `runtime.Commit` 应该自然地融入句子；路径和较长的参数可以完整查看，也能直接复制。表格、图表和展开的执行记录都服务于回答本身，保留必要的细节，同时避免过重的边框和重复的标题。",
  "",
  "完成检查后，阅读者应当能够快速判断结论、证据与下一步操作。即使切换到深色主题、放大字号，或者同时打开右侧工作区，这些层级和间距也应保持清晰。",
  "",
  "#### Verification details",
  "",
  "Inspect the captured result before returning to the conversation.",
  "",
  "##### Keyboard and focus",
  "",
  "Keep the selected material reachable without losing the original reading position.",
  "",
  "###### Narrow reading views",
  "",
  "长标题和正文应保持明确的间隔，嵌套层级依靠字号、字重和留白共同表达。",
].join("\n");

const LONG_RESPONSE = message("assistant", "item_long_response", LONG_RESPONSE_MARKDOWN);

export function timingReport(after: boolean): string {
  const times = [
    24, 23, 26, 25, 22, 28, 23, 26, 23, 27, 22, 28, 25, 23, 24, 26, 24, 28, 24, 22, 23, 25, 24, 28,
    23, 26, 24, 22, 28, 26,
  ];
  return [
    after ? "Workspace switch · warm cache" : "Workspace switch · cold cache",
    ...times.map((time, index) => {
      const elapsed = !after && index === 26 ? 183 : time;
      return `Trial ${String(index + 1).padStart(2, "0")}    ${elapsed} ms    Editor ready`;
    }),
  ].join("\n");
}

const CODE_READING_SOURCE = Array.from(
  { length: 48 },
  (_, index) =>
    `const observation${String(index + 1).padStart(2, "0")} = { owner: "Runtime", accepted: true };`,
).join("\n");

const CODE_READING_MARKDOWN = [
  "## Captured boundary review",
  "",
  "Read the accepted observations, then continue with the conclusion.",
  "",
  "```typescript",
  CODE_READING_SOURCE,
  "```",
  "",
  "The explanation continues with the same reading rhythm.",
].join("\n");

const TABLE_READING_MARKDOWN = [
  "Compare the complete recorded observations.",
  "",
  "| Observation | Owner | Checks |",
  "| --- | --- | ---: |",
  ...Array.from({ length: 80 }, (_, index) => {
    const row = index + 1;
    let owner = "Application boundary for recorded observation";
    if (row === 1) owner = "Read `README.md:1` for context";
    if (row === 18) owner = "Read `reading-blocks.md:64` for evidence";
    return `| Observation ${row} | ${owner} | ${row} |`;
  }),
  "",
  "The second half accounts for most of the checks.",
  "",
  // Keep the extra separator cell from a real response. Copy should preserve the source.
  "| Observations | Checks | First reference |",
  "| --- | --- | ---: | --- |",
  "| 1–40 | 820 | `README.md:1` |",
  "| 41–80 | 2,420 | No additional references |",
  "",
  "All 80 observations account for 3,240 checks.",
].join("\n");

const stops = Array.from({ length: 16 }, (_, i) => i);
const twoDigits = (n: number) => String(n).padStart(2, "0");
const timetable = (hour: number) =>
  stops.map((stop) => {
    const minutes = 2 + stop * 7;
    return `${twoDigits(hour + Math.floor(minutes / 60))}:${twoDigits(minutes % 60)}:00`;
  });
const stopHeading = [
  `| 班次 | ${stops.map((i) => `第${twoDigits(i + 1)}站`).join(" | ")} |`,
  "| --- |" + " --- |".repeat(stops.length),
];
const WIDE_TABLES = [
  ...stopHeading,
  `| 早班 | ${timetable(7).join(" | ")} |`,
  `| 午班 | ${timetable(12).join(" | ")} |`,
  `| 晚班 | ${timetable(19).join(" | ")} |`,
  "",
  ...stopHeading,
  `| 记录 | ${stops.map((i) => `\`README.md:${i + 1}\``).join(" | ")} |`,
].join("\n");

function hourlyCounts(days: number) {
  return [
    "| 日期 | 06:00 | 07:00 | 08:00 | 09:00 | 10:00 | 11:00 | 12:00 | 13:00 | 14:00 | 15:00 | 16:00 | 17:00 | 18:00 |",
    "| --- |" + " ---: |".repeat(13),
    ...Array.from({ length: days }, (_, day) => {
      const counts = Array.from({ length: 13 }, (_, hour) => (17 * hour + day * 7 + 14) % 41);
      return `| 5月${day + 1}日 | ${counts.join(" | ")} |`;
    }),
  ].join("\n");
}

const NUMERIC_TABLES = [
  hourlyCounts(28),
  "",
  "| 年份 | 2020 | 2021 | 2022 | 2023 | 2024 | 2025 | 2026 | 2027 | 2028 | 2029 | 2030 | 2031 | 2032 |",
  "| --- |" + " ---: |".repeat(13),
  "| 人数 | 17 | 34 | 20 | 27 | 13 | 30 | 16 | 33 | 19 | 26 | 22 | 29 | 15 |",
  "",
  "| 巡检 | 06:30:12 | 07:37:16 | 08:24:56 | 09:15:00 | 10:07:07 | 11:07:07 | 12:07:07 | 13:07:07 | 14:07:07 | 15:07:07 |",
  "| --- |" + " ---: |".repeat(10),
  "| 人数 | 20 | 27 | 13 | 30 | 16 | 33 | 19 | 26 | 22 | 29 |",
].join("\n");

// Overflow both the transcript's render window and the turn rail at desktop size.
const LONG_CONVERSATION = Array.from({ length: 80 }, (_, index) => {
  const turn = index + 1;
  const question = `Question ${turn}: what changed?`;
  return [
    message(
      "user",
      `item_conversation_prompt_${turn}`,
      turn === 40 ? [question, timingReport(false)] : question,
    ),
    message(
      "assistant",
      `item_conversation_answer_${turn}`,
      [
        `Checkpoint ${turn} records the change as marker${turn}.`,
        "",
        "The reader keeps this paragraph long enough to give every answer a realistic height,",
        "so the conversation extends far beyond one viewport and its render window.",
        ...(turn === 40 ? ["", TABLE_READING_MARKDOWN, "", CODE_READING_MARKDOWN] : []),
      ].join("\n"),
    ),
  ];
}).flat();

export const READING_BLOCKS_MARKDOWN = [
  "## Reading notes",
  "",
  "The review keeps observations, evidence and follow-up work in a clear reading order.",
  "",
  "### Quoted evidence",
  "",
  "> The Runtime owns the durable facts and their transitions.",
  ">",
  "> The client renders those facts without advancing a second state machine.",
  "",
  "### Evidence and next steps",
  "",
  "> Before publishing a result, retain the evidence used to reach it.",
  ">",
  "> - Keep the accepted read with its requested file.",
  "> - Verify the consumer of the public contract.",
  ">",
  "> Continue only after the recorded result can be explained.",
  "",
  "### Nested context",
  "",
  "> Preserve the original observation in the surrounding review.",
  ">",
  "> > 中文引用也需要保留完整的段落边界。",
  "> >",
  "> > 后续说明应当自然地衔接，不让两段文字粘在一起。",
  ">",
  "> The surrounding review then resumes with the same reading rhythm.",
  "",
  "### Detailed steps",
  "",
  "1. Capture the result before reviewing the details.",
  "",
  "   - Keep the response tied to its accepted request.",
  "   - Preserve the source for later comparison.",
  "",
  "   Resume the explanation after the nested evidence.",
  "2. Verify the projected view and its public actions.",
  "",
  "> 1. [x] Preserve the accepted result",
  ">",
  ">    Keep this follow-up paragraph in the same recorded task.",
  "> 2. [ ] Review the next projection",
  "",
  "### Source references",
  "",
  "The implementation lives in apps/web/src/features/chat/message/ui/markdown/markdownComponents.tsx:12:3. Continue reading the surrounding explanation without a separate block.",
  "",
  "在 src/main.ts:12:3 中检查边界，保持文件引用与中文正文的阅读节奏。",
  "",
  "Review README.md:15:2 before publishing, then inspect apps/web/package.json. The sentence keeps its final punctuation.",
  "",
  "### Reference material",
  "",
  "Read [the protocol guide][protocol] before continuing. The [implementation notes][] explain how the accepted result reaches its consumer.",
  "",
  "The recorded release is available at https://example.test/runtime/releases. Keep its address with the surrounding explanation.",
  "",
  'Read the [**Review** `guide`](https://example.test/runtime/review "Accepted evidence and follow-up") before publishing the next result.',
  "",
  "An [unavailable source](javascript:alert%281%29) remains part of the recorded explanation.",
  "",
  '[protocol]: https://example.test/sdk/go/protocol "Accepted protocol contract"',
  "[implementation notes]: https://example.test/runtime/implementation",
].join("\n");

const REFERENCE_NOTES_MARKDOWN = [
  "## A clear answer with supporting notes",
  "",
  "The consumer keeps the accepted observation next to the decision it supports.[^边界] The explanation continues along the same reading edge, without turning the reference into a separate object.",
  "",
  "### What to verify",
  "",
  "- Keep the original request with its accepted result.",
  "- Read the surrounding context before advancing the next state.",
  "- Preserve the public contract when the view becomes narrower.",
  "",
  "中文说明也应保留完整的引用关系，第二次引用返回到它自己所在的位置。[^边界]",
  "",
  'The [protocol guide](https://example.test/runtime-guide "Read the recorded contract") supplies the public vocabulary. The answer then resumes in ordinary prose.',
  "",
  "[^边界]: The Runtime owns the durable fact. The client reads an accepted projection.",
  "",
  "    Supporting context stays in a second paragraph, with enough room to distinguish it from the main answer.",
].join("\n");

export const CALLOUT_MARKDOWN = [
  "## Notes that belong to the answer",
  "",
  "The review should read as one answer, with supporting notes kept close to the evidence.",
  "",
  "> [!NOTE]",
  "> Keep the accepted result with the observation that explains it.",
  ">",
  "> A second paragraph adds context without starting a separate card.",
  "",
  "The explanation resumes along the same reading edge, so the next decision stays easy to follow.",
  "",
  "> [!WARNING]",
  "> 更新之前，请先检查 `runtime.Commit` 的调用边界，并保留本次审阅的上下文。",
  ">",
  "> - Confirm the recorded result.",
  "> - Review the consumer before continuing.",
  "",
  "> A plain quotation remains an ordinary part of the review.",
  "",
  "The answer ends with its conclusion, rather than another layer of interface chrome.",
].join("\n");

const CALLOUT_RESPONSE = message("assistant", "item_callout_response", CALLOUT_MARKDOWN);

const MATH_RESPONSE = message(
  "assistant",
  "item_math_response",
  [
    "## A readable derivation",
    "",
    "计算结果应当与正文沿用同一条阅读边界。Inline math such as $E = mc^2$ stays in its sentence.",
    "",
    "$$",
    "E = mc^2",
    "$$",
    "",
    "### A wide objective",
    "",
    "$$",
    "\\mathcal{L}(\\theta) = \\sum_{i=1}^{N} \\left[-y_i \\log p_{\\theta}(x_i) - (1-y_i)\\log(1-p_{\\theta}(x_i))\\right] + \\lambda\\sum_{j=1}^{M}\\theta_j^2 + \\mu\\sum_{k=1}^{K}\\left|\\theta_{k+1}-\\theta_k\\right| + \\gamma\\operatorname{Var}_{i=1}^{N}\\left[p_{\\theta}(x_i)\\right] \\tag{1}",
    "$$",
    "",
    "The equation remains one mathematical expression. Its first term and final tag both need to stay reachable.",
    "",
    "### A wide matrix",
    "",
    "$$",
    "A = \\begin{bmatrix}a_{1,1} & a_{1,2} & a_{1,3} & a_{1,4} & a_{1,5} & a_{1,6} & a_{1,7} & a_{1,8} & a_{1,9} & a_{1,10}\\\\a_{2,1} & a_{2,2} & a_{2,3} & a_{2,4} & a_{2,5} & a_{2,6} & a_{2,7} & a_{2,8} & a_{2,9} & a_{2,10}\\end{bmatrix}",
    "$$",
    "",
    "### A tall expression",
    "",
    "$$",
    "F(x) = \\frac{\\displaystyle\\sum_{i=1}^{N}\\frac{x_i^2}{1+x_i}}{\\sqrt{\\frac{1+\\sum_{j=1}^{M}x_j^2}{1+\\left|\\sum_{j=1}^{M}x_j\\right|}}}",
    "$$",
    "",
    "After the derivation, the explanation resumes in ordinary prose without changing the reading measure.",
  ].join("\n"),
);

const NARRATIVE_TURN_1 = message(
  "user",
  "item_n_ask1",
  "Pull the retry logic out of checkout into its own hook, run the tests, then show me the tradeoffs.",
);

function narrativeTool(
  id: string,
  tool: FixtureTool,
  args: Record<string, unknown>,
  result?: unknown,
): Item {
  return {
    ...item(id, ROOT_RUN_ID, "2026-07-31T08:01:04.000Z"),
    kind: "tool",
    state: "settled",
    finishedAt: "2026-07-31T08:01:04.120Z",
    body: toolBody(tool, { arguments: args, ...(result === undefined ? {} : { result }) }),
  };
}

const NARRATIVE_ANSWER_1 = message(
  "assistant",
  "item_n_answer1",
  [
    "## The extracted hook",
    "",
    "The key is pinning the idempotency key to a `useRef` so the whole retry cycle shares one — otherwise every attempt reads as a new order at the gateway.",
    "",
    "- **Exponential backoff**: 400ms → 800ms → 1600ms, three attempts;",
    "- **Cancellable**: aborts on unmount and stops writing state;",
    "- **Observable**: every failure reports a `payment.retry` event.",
    "",
    "## Strategy comparison",
    "",
    "| Strategy | P95 success | Double-charge risk | Cost |",
    "| --- | --- | --- | --- |",
    "| Fixed interval | 91.2% | High | Low |",
    "| Exponential backoff | 96.8% | Medium | Low |",
    "| Backoff + jitter + key | 98.4% | Low | Medium |",
    "| Server-side replay queue | 99.1% | Low | High |",
    "",
    "Sampled from the payment gateway over 2026-07, n = 41,208.",
  ].join("\n"),
);

const NARRATIVE_TURN_2 = message(
  "user",
  "item_n_ask2",
  "There are still a few double charges in production. Check the errors and give me two fixes.",
);

const NARRATIVE_ANSWER_2 = message(
  "assistant",
  "item_n_answer2",
  [
    "## Two ways to fix it",
    "",
    "Both remove the double charge; they differ in which layer owns the key's lifetime.",
    "",
    "1. **Key follows the order** — mint it once at checkout and persist it, so a refresh reuses it. Two files, no backend work.",
    "2. **Server issues the key** — the checkout endpoint returns an intent id and the client only forwards it. Five files, one backend day.",
  ].join("\n"),
);

const NARRATIVE_TURN_3 = message(
  "user",
  "item_n_ask3",
  "Go with the first one, and add a regression test for the refresh case.",
);

function settledQuestion(
  id: string,
  fields: Field[],
  createdAt: string,
  resolution: Resolution,
  asker?: Asker,
): Item {
  return {
    ...item(id, ROOT_RUN_ID, createdAt),
    kind: "question",
    state: resolution.resolvedBy === "owner" ? "settled" : "canceled",
    finishedAt: resolution.at,
    body: { type: "question", asker, fields, resolution },
  };
}
const CANCELED_QUESTION = settledQuestion(
  "item_canceled_question",
  [{ kind: "text", prompt: "Should the review cover the CLI too?" }],
  "2026-07-31T08:00:08.000Z",
  { at: "2026-07-31T08:00:12.000Z", resolvedBy: "cancel" },
);
const NARRATIVE_ANSWERED_QUESTION = settledQuestion(
  "item_n_question",
  [
    {
      header: "Key",
      kind: "single",
      prompt: "Where should the idempotency key be minted?",
      choices: [{ label: "At checkout" }, { label: "On the server" }],
    },
    { header: "Rollout", kind: "text", prompt: "Anything to hold back?" },
  ],
  "2026-07-31T08:01:30.000Z",
  {
    at: "2026-07-31T08:01:34.000Z",
    decision: "answer",
    resolvedBy: "owner",
    values: [{ chosen: ["At checkout"] }, { text: "Ship behind the existing payments flag." }],
  },
);
const NARRATIVE_COMPACTION: Item = {
  ...item("item_n_compaction", ROOT_RUN_ID, "2026-07-31T08:02:00.000Z"),
  kind: "compaction",
  state: "settled",
  finishedAt: "2026-07-31T08:02:00.000Z",
  body: {
    type: "compaction",
    summary: "Earlier tool output folded into a summary.",
  },
};
function request(itemId: string, runId: string, createdAt: string) {
  return {
    ...SCOPE,
    id: "request_" + itemId,
    answer: ACTION,
    itemId,
    runId,
    rootRunId: ROOT_RUN_ID,
    createdAt,
    requiredCount: 1,
  };
}
function approval(value: Item): Request {
  if (value.body.type !== "tool") throw new Error("No tool in the visual request");
  const { arguments: args, tool, title, target } = value.body;
  const builtin = tool.origin === "builtin" && tool.name;
  const writes = builtin === "edit" || builtin === "apply_patch";
  return {
    ...request(value.id, value.runId, value.createdAt),
    kind: "approval",
    options: {
      editableFields: Object.keys(args as object).filter(
        (name) => builtin !== "edit" || name !== "path",
      ),
      remember: [],
      proposal: {
        tool,
        title,
        targetLabel: target,
        arguments: args,
        digest: "5".repeat(64),
        risk: {
          level: writes ? "medium" : "high",
          reasons: [writes ? "workspaceWrite" : builtin ? "workspaceCommand" : "externalTool"],
        },
      },
    },
  };
}
function pendingApproval(body: ReturnType<typeof toolBody>): RuntimeAgentSessionSnapshot {
  const call: Item = {
    ...item("item_approval", ROOT_RUN_ID, CREATED_AT),
    kind: "tool",
    state: "open",
    body,
  };
  return {
    runs: [run("waiting")],
    items: [PROMPT, COMMENTARY_RESPONSE, call],
    requests: [approval(call)],
  };
}

function pendingQuestion(
  id: string,
  fields: Field[],
  asker?: Asker,
  before: Item[] = [],
): RuntimeAgentSessionSnapshot {
  const createdAt = "2026-07-31T08:00:09.000Z";
  return {
    runs: [run("waiting")],
    items: [
      PROMPT,
      COMMENTARY_RESPONSE,
      ...before,
      {
        ...item(id, ROOT_RUN_ID, createdAt),
        kind: "question",
        state: "open",
        body: { type: "question", asker, fields },
      },
    ],
    requests: [
      { ...request(id, ROOT_RUN_ID, createdAt), kind: "question", options: { asker, fields } },
    ],
  };
}

function travelTool(name: string): ToolID {
  return { origin: "mcp", server: "travel", name, fingerprint: "4".repeat(64) };
}

function travelCall(id: string, name: string, args: Record<string, unknown>): Item {
  return {
    ...item(id, ROOT_RUN_ID, "2026-07-31T08:00:08.000Z"),
    kind: "tool",
    state: "open",
    body: toolBody(travelTool(name), { arguments: args }),
  };
}

const TRAVEL_FORM: Field[] = [
  {
    kind: "text",
    prompt: "Destination",
    description: "A city, or the code of its airport",
    required: true,
    minimum: 3,
    maximum: 40,
  },
  {
    kind: "text",
    format: "integer",
    prompt: "Guests",
    required: true,
    minimum: 1,
    maximum: 8,
    proposed: { text: "2" },
  },
  { kind: "text", format: "date", prompt: "Arrival", required: true },
  { kind: "confirm", prompt: "Breakfast" },
  {
    kind: "multi",
    prompt: "Extras",
    maximum: 2,
    choices: [{ label: "Sea view" }, { label: "Parking" }, { label: "Late check-out" }],
  },
];

const TRAVEL_CONSENT = settledQuestion(
  "item_travel_consent",
  [],
  "2026-07-31T08:00:04.000Z",
  { at: "2026-07-31T08:00:06.000Z", decision: "answer", resolvedBy: "owner", values: [] },
  { name: "travel", message: "May the travel agency look up your past bookings?" },
);

const TRAVEL_DETAILS = settledQuestion(
  "item_travel_details",
  TRAVEL_FORM.slice(0, 4),
  "2026-07-31T08:00:06.000Z",
  {
    at: "2026-07-31T08:00:07.000Z",
    decision: "answer",
    resolvedBy: "owner",
    values: [{ text: "Lisbon" }, { text: "2" }, { text: "2026-08-14" }, { chosen: ["Yes"] }],
  },
  { name: "travel", message: "A few details about your last stay." },
);
function proposedPlan(version: string, steps: readonly string[]): Plan {
  return {
    author: {
      installationId: VISUAL_COMPONENT_INSTALLATION,
      contributionId: "plans",
      contractDigest: "6".repeat(64),
    },
    id: "plan_visual",
    sessionId: SESSION_ID,
    version,
    updatedAt: CREATED_AT,
    steps: steps.map((description, index) => ({
      id: `step_${index + 1}`,
      description,
      status: "pending",
    })),
  };
}
function planReview(id: string, createdAt: string, plan: Plan, resolution?: Resolution): Item {
  return {
    ...item(id, ROOT_RUN_ID, createdAt),
    kind: "planReview",
    state: resolution ? "settled" : "open",
    finishedAt: resolution?.at,
    body: { type: "planReview", plan, resolution },
  };
}
/** The first draft went back with a reason, the second waits. */
function pendingPlanReview(): Pick<RuntimeAgentSessionSnapshot, "items" | "requests"> {
  const id = "item_plan_review";
  const createdAt = "2026-07-31T08:00:09.000Z";
  const plan = proposedPlan("2", [
    "Move the idempotency check ahead of the flush and keep both in one transaction",
    "Return the first receipt when a key repeats",
    "Cover the restart between commit and receipt",
    "Run the Runtime acceptance suite",
  ]);
  return {
    items: [
      PROMPT,
      planReview(
        "item_plan_review_draft",
        "2026-07-31T08:00:04.000Z",
        proposedPlan("1", ["Move the idempotency check", "Run the Runtime acceptance suite"]),
        {
          at: "2026-07-31T08:00:07.000Z",
          decision: "requestChanges",
          reason: "Say how a repeated key is answered, and test the restart.",
          resolvedBy: "owner",
        },
      ),
      COMMENTARY_RESPONSE,
      planReview(id, createdAt, plan),
    ],
    requests: [{ ...request(id, ROOT_RUN_ID, createdAt), kind: "planReview", options: { plan } }],
  };
}
const CHILD_TOOL: Item = {
  ...item("item_child_approval", "run_child", "2026-07-31T08:00:06.000Z"),
  kind: "tool",
  state: "open",
  body: toolBody("shell", { arguments: { command: "go list -deps ./..." } }),
};
const NARRATIVE_TOOL: Item = {
  ...item("item_n_approval", ROOT_RUN_ID, "2026-07-31T08:02:20.000Z"),
  kind: "tool",
  state: "open",
  body: toolBody("shell", { arguments: { command: "rm -rf node_modules .next && pnpm install" } }),
};

const BASE: RuntimeAgentSessionSnapshot = {
  runs: [],
  items: [],
};

const after = (time: string, seconds: number) =>
  new Date(Date.parse(time) + seconds * 1000).toISOString();

/** The call that hands a task over. It stays open until the subagent is done. */
function handOver(
  id: string,
  runId: string,
  createdAt: string,
  task: { summary: string; instructions: string },
  ended?: { finishedAt: string; outcome: Run["outcome"]; answer?: string },
): Item {
  const call = {
    ...item(id, runId, createdAt),
    kind: "tool" as const,
    finishedAt: ended?.finishedAt,
  };
  const { answer, outcome } = ended ?? {};
  switch (outcome?.kind) {
    case undefined:
      return { ...call, state: "open", body: toolBody("delegate_task", { arguments: task }) };
    case "completed":
      return {
        ...call,
        state: "settled",
        body: toolBody("delegate_task", { arguments: task, result: { reply: answer } }),
      };
    case "canceled":
      return {
        ...call,
        state: "canceled",
        body: {
          ...toolBody("delegate_task", { arguments: task }),
          problem: { code: "child_run_canceled", recovery: "review" as const },
        },
      };
    default:
      return {
        ...call,
        state: "failed",
        body: toolBody("delegate_task", { arguments: task, failure: answer }),
      };
  }
}

const FINISHED_SUBAGENTS: ReadonlyArray<{
  id: string;
  seconds: number;
  task: { summary: string; instructions: string };
  outcome: Run["outcome"];
  /** What the call that handed the task over got back. */
  answer?: string;
}> = [
  {
    id: "run_fan_ok",
    seconds: 41,
    task: {
      summary: "Check the module graph",
      instructions:
        "List what `runtime/internal` imports, package by package.\n\nName every import that points from the domain to an adapter.",
    },
    outcome: { kind: "completed" },
    answer:
      "The graph is clean. **214 packages**, and none of them imports an adapter from `domain`.\n\n- `application` reaches storage through four interfaces\n- `bootstrap` is the only package that sees both sides",
  },
  {
    id: "run_fan_err",
    seconds: 12,
    task: {
      summary: "Rebuild the provider fixtures",
      instructions: "Run the fixture generator and say which files change.",
    },
    outcome: {
      kind: "failed",
      problem: {
        code: "tool_failed",
        recovery: "review",
        message: "The fixture generator exited 1.",
      },
    },
    answer: "The fixture generator exited 1.",
  },
  {
    id: "run_fan_canceled",
    seconds: 9,
    task: {
      summary: "Survey the CLI surface",
      instructions: "List every command of the CLI with its flags.",
    },
    outcome: { kind: "canceled", detail: "The user canceled this delegation." },
  },
  {
    id: "run_fan_trace",
    seconds: 134,
    task: {
      summary: "Trace every call that can write to the session store while a Run is still open",
      instructions: "Follow each writer back to the command that starts it.",
    },
    outcome: { kind: "completed" },
    answer:
      "Three commands can write while a Run is open: sending a message, answering a request and stopping the Run. Each of them goes through the same transaction, so a reader sees either all of a change or none of it.",
  },
];

const FINISHED_SUBAGENT_RUNS: Run[] = FINISHED_SUBAGENTS.map(({ id, seconds, outcome }) =>
  run("finished", {
    id,
    createdAt: "2026-07-31T08:00:07.000Z",
    finishedAt: after("2026-07-31T08:00:07.000Z", seconds),
    outcome,
    parentRunId: ROOT_RUN_ID,
    rootRunId: ROOT_RUN_ID,
    spawnedByItemId: `item_${id}`,
  }),
);

const FINISHED_SUBAGENT_CALLS: Item[] = FINISHED_SUBAGENTS.map(
  ({ id, seconds, task, outcome, answer }) =>
    handOver(`item_${id}`, ROOT_RUN_ID, "2026-07-31T08:00:07.000Z", task, {
      finishedAt: after("2026-07-31T08:00:07.000Z", seconds),
      outcome,
      answer,
    }),
);

export const RUNTIME_AGENT_SESSION_SNAPSHOTS: Readonly<
  Record<VisualAgentState, RuntimeAgentSessionSnapshot>
> = {
  empty: BASE,
  "runtime-down": BASE,
  "new-session": BASE,
  feedback: {
    runs: [run("finished", { finishedAt: CREATED_AT, outcome: { kind: "completed" } })],
    items: [PROMPT, { ...RESPONSE, evidenceDigest: "c".repeat(64) }],
  },
  idle: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, RESPONSE],
  },
  "history-paged": {
    runs: [run("finished", { finishedAt: CREATED_AT, outcome: { kind: "completed" } })],
    items: LONG_CONVERSATION.slice(-16),
    earlierPage: { cursor: "visual-earlier-page", items: LONG_CONVERSATION.slice(-32, -16) },
  },
  "answer-opening": {
    runs: [run("running")],
    items: [PROMPT],
    plan: RUNNING_PLAN,
  },
  running: {
    runs: [run("running")],
    items: [PROMPT],
    plan: RUNNING_PLAN,
  },
  steer: {
    runs: [run("running")],
    items: [PROMPT],
    plan: LONG_PLAN,
  },
  waiting: pendingApproval(
    toolBody("shell", {
      arguments: { description: "Run the race detector", command: "go test -race ./..." },
    }),
  ),
  "waiting-patch": pendingApproval(
    toolBody("apply_patch", {
      arguments: {
        patch:
          "--- a/docs/atomicity.md\n+++ b/docs/atomicity.md\n@@ -1,4 +1,4 @@\n # Atomicity\n \n-The framework owns the transaction.\n+The application owns the transaction.\n Commit the receipt and the session together.\n",
      },
    }),
  ),
  "waiting-edit": pendingApproval(
    toolBody("edit", {
      arguments: {
        path: "docs/atomicity.md",
        old_string: "The framework owns the transaction.",
        new_string: "The application owns the transaction.",
      },
    }),
  ),
  "waiting-plugin": pendingApproval({
    ...toolBody(pluginTool("memory_add", VISUAL_MEMORY_INSTALLATION), {
      arguments: { content: "The race detector must pass before a release.", kind: "fact" },
    }),
    title: "Remember",
  }),
  "question-multi": pendingQuestion("item_question_multi", [
    {
      kind: "multi",
      allowCustom: true,
      header: "Gates",
      prompt: "Which gates should run before the release?",
      choices: [
        {
          label: "Race detector",
          description: "Exercise concurrency and cancellation paths.",
        },
        {
          label: "Visual suite",
          description: "Verify light, dark, long-content, and HITL states.",
        },
        {
          label: "Conformance",
          description: "Replay the canonical wire samples against the schema.",
        },
        {
          label:
            "Run all release checks for the selected workspace and include concurrency diagnostics",
        },
        {
          label:
            "Run all release checks for the selected workspace and include accessibility diagnostics",
          description: "Keep the full option visible before choosing a release gate.",
        },
      ],
    },
  ]),

  "question-server": pendingQuestion(
    "item_travel_form",
    TRAVEL_FORM,
    { name: "travel", message: "Where should the trip go?" },
    [
      settledTool(
        "item_travel_history",
        travelTool("past_bookings"),
        { limit: 5 },
        "Lisbon, 3 nights in May.",
      ),
      TRAVEL_CONSENT,
      TRAVEL_DETAILS,
      travelCall("item_travel_booking", "book_trip", { nights: 3 }),
    ],
  ),
  consent: pendingQuestion(
    "item_travel_terms",
    [],
    {
      name: "travel",
      message: "The fare cannot be changed once it is booked.\nBook it for 184 euros?",
    },
    [travelCall("item_travel_booking", "book_trip", { nights: 3 })],
  ),
  question: pendingQuestion("item_question", [
    {
      kind: "single",
      header: "Gate",
      prompt: "Which gate should run next?",
      choices: [
        {
          label: "Race detector",
          description: "Exercise concurrency and cancellation paths.",
        },
        {
          label: "Visual suite",
          description: "Verify light, dark, long-content, and HITL states.",
        },
      ],
    },
    {
      kind: "text",
      header: "Context",
      prompt: "What should this gate protect?",
    },
  ]),
  "plan-review": { runs: [run("waiting")], ...pendingPlanReview() },
  terminal: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, RESPONSE],
  },
  "stopped-before-reply": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:02.000Z",
        outcome: { kind: "canceled" },
      }),
    ],
    items: [PROMPT],
  },
  canceled: {
    inputs: [
      {
        delivery: {
          rootRunId: ROOT_RUN_ID,
          userItemId: "item_canceled_steer",
          origin: "steer",
          sequence: "2",
          acceptedAt: "2026-07-31T08:00:10.000Z",
          resolvedAt: "2026-07-31T08:00:12.000Z",
          disposition: "notApplied",
          observation: "notIncluded",
          reason: "cancelled",
        },
        blocks: [{ kind: "text", text: "Check the archive before finishing the review." }],
      },
    ],
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: {
          kind: "canceled",
          detail: "Stopped after the requested review.",
        },
      }),
    ],
    items: [PROMPT, COMMENTARY_RESPONSE, CANCELED_QUESTION],
  },
  error: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: {
          kind: "failed",
          problem: {
            code: "provider_rejected",
            recovery: "review",
            message: "the requested model is unavailable",
          },
        },
      }),
    ],
    items: [PROMPT],
  },
  "provider-error": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: {
          kind: "failed",
          problem: {
            code: "provider_rejected",
            recovery: "review",
            message: "The model provider rejected the request",
          },
        },
      }),
    ],
    items: [PROMPT],
  },
  recovery: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "lost", lossReason: "restart" },
      }),
    ],
    items: [PROMPT],
  },
  "unknown-outcome": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "lost", lossReason: "unresolvedEffects" },
      }),
    ],
    items: [
      PROMPT,
      unanswered("item_publish", toolBody("shell", { arguments: { command: "npm publish" } })),
      unanswered(
        "item_push",
        toolBody("shell", {
          arguments: {
            description: "Push the release tag",
            command: "git push origin v2.4.0",
          },
        }),
      ),
    ],
  },
  "cwd-missing": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, RESPONSE],
  },
  delegated: {
    runs: [
      run("running"),
      run("waiting", {
        id: "run_child",
        createdAt: "2026-07-31T08:00:03.000Z",
        parentRunId: ROOT_RUN_ID,
        rootRunId: ROOT_RUN_ID,
        spawnedByItemId: "item_delegate",
      }),
      ...FINISHED_SUBAGENT_RUNS,
      run("running", {
        id: "run_nested",
        createdAt: "2026-07-31T08:00:05.000Z",
        parentRunId: "run_child",
        rootRunId: ROOT_RUN_ID,
        spawnedByItemId: "item_nested_delegate",
      }),
    ],
    items: [
      PROMPT,
      COMMENTARY_RESPONSE,
      handOver("item_delegate", ROOT_RUN_ID, "2026-07-31T08:00:02.000Z", {
        summary: "Audit Agent Framework ownership",
        instructions:
          "Read the packages of the Agent Framework and say what each of them owns.\n\n- Start with `agent/run`\n- Look for application types that leaked into it\n- Run `go list -deps` once you know which packages matter",
      }),
      message(
        "assistant",
        "item_child_response",
        `The framework remains generic. I found no application persistence type in its production graph.\n\n${LONG_RESPONSE_MARKDOWN}`,
        "run_child",
        "commentary",
      ),
      handOver("item_nested_delegate", "run_child", "2026-07-31T08:00:04.000Z", {
        summary: "Verify package dependencies",
        instructions: "Search the runtime for imports that skip a layer.",
      }),
      message(
        "assistant",
        "item_nested_response",
        "Package graph verification is still running.",
        "run_nested",
        "commentary",
      ),
      CHILD_TOOL,
      ...FINISHED_SUBAGENT_CALLS,
      ...FINISHED_SUBAGENTS.flatMap(({ id, answer }) =>
        answer ? [message("assistant", `item_${id}_answer`, answer, id)] : [],
      ),
      {
        ...item("item_nested_running", "run_nested", "2026-07-31T08:00:06.000Z"),
        kind: "tool",
        state: "open",
        body: toolBody("grep", { arguments: { pattern: "grid-cols-subgrid", path: "runtime" } }),
      },
    ],
    requests: [approval(CHILD_TOOL)],
  },
  "long-content": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, LONG_RESPONSE],
  },
  "pasted-text": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      message("user", "item_prompt", [
        "Which trial was slowest? Show how to find ties.",
        timingReport(false),
      ]),
      message(
        "assistant",
        "item_response",
        [
          "**Trial 27** took **183 ms**, 155 ms longer than the next slowest trial.",
          "",
          "| Elapsed | Trials |",
          "| ---: | ---: |",
          "| 22–28 ms | 29 |",
          "| 183 ms | 1 |",
          "",
          "```ts",
          "type Trial = { id: number; ms: number };",
          "",
          "function slowest(trials: Trial[]) {",
          "  const peak = Math.max(...trials.map(({ ms }) => ms));",
          "  return trials.filter(({ ms }) => ms === peak);",
          "}",
          "```",
          "",
          "Run trial 27 with a warm cache to see whether the delay repeats.",
        ].join("\n"),
      ),
    ],
  },
  "long-conversation": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: LONG_CONVERSATION,
  },
  "prose-blocks": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, message("assistant", "item_reading_blocks", READING_BLOCKS_MARKDOWN)],
  },
  "code-reading": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, message("assistant", "item_code_reading", CODE_READING_MARKDOWN)],
  },
  "code-history": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      message("assistant", "item_code_history_answer", CODE_READING_MARKDOWN),
      message(
        "user",
        "item_code_history_follow_up",
        "Inspect the source behind those observations before changing anything.",
      ),
      message(
        "assistant",
        "item_code_history_reply",
        "I inspected the source; every observation is still owned by the Runtime.",
      ),
    ],
  },
  "table-reading": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, message("assistant", "item_table_reading", TABLE_READING_MARKDOWN)],
  },
  "wide-tables": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      message("user", "item_schedule_prompt", "对比三班车的到站时间，列出各站的记录。"),
      message("assistant", "item_schedule", WIDE_TABLES),
    ],
  },
  "numeric-tables": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      message("user", "item_counts_prompt", "列出逐小时客流、年度预测和巡检人数。"),
      message("assistant", "item_counts", NUMERIC_TABLES),
    ],
  },
  "diagram-reading": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      message("user", "item_diagram_prompt", "Which greeting did the reviewer approve?"),
      message(
        "assistant",
        "item_diagram_answer",
        [
          "The reviewer changed the proposal to **Hello Paris**.",
          "",
          "```mermaid",
          "flowchart LR",
          '  A["Hello Kyoto"] -->|apply_patch| B["Hello London"]',
          '  B -->|审批修订| C["Hello Paris"]',
          "```",
          "",
          "The agent checked the file again before replying.",
          "",
          "```mermaid",
          "sequenceDiagram",
          "  participant A as Agent",
          "  participant R as Runtime",
          "  participant O as Reviewer",
          "  participant F as Workspace",
          "  A->>R: Propose Hello London",
          "  R->>O: Review greeting.ts",
          "  O->>R: Approve Hello Paris",
          "  R->>F: Apply the approved change",
          "  A->>F: Read greeting.ts",
          "  F-->>A: Hello Paris",
          "```",
        ].join("\n"),
      ),
    ],
  },
  "reference-notes": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      cited(message("assistant", "item_notes_1", REFERENCE_NOTES_MARKDOWN), NOTES_CITATIONS),
      cited(
        message(
          "assistant",
          "item_notes_2",
          REFERENCE_NOTES_MARKDOWN.replace("A clear answer", "Another answer"),
        ),
        NOTES_CITATIONS.slice(0, 1),
      ),
    ],
  },
  callouts: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, CALLOUT_RESPONSE],
  },
  "math-content": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [PROMPT, MATH_RESPONSE],
  },
  narrative: {
    runs: [run("waiting")],
    items: [
      NARRATIVE_TURN_1,
      narrativeTool(
        "item_n_read",
        "read",
        {
          path: "packages/alpha/checkout/跨区域账单/payment-retry/captured-order/client/Checkout.tsx",
        },
        { content: "export function Checkout() {\n  …\n}\n", total_lines: 212 },
      ),
      narrativeTool(
        "item_n_read_2",
        "read",
        {
          path: "packages/beta/checkout/跨区域账单/payment-retry/captured-order/client/Checkout.tsx",
        },
        {
          content: "export function Checkout() {\n  const order = usePaymentDraft();\n  …\n}\n",
          total_lines: 148,
        },
      ),
      narrativeTool(
        "item_n_read_3",
        "read",
        { path: "src/checkout/api/pay.ts" },
        { content: "export async function pay() {\n  …\n}\n", total_lines: 96 },
      ),
      narrativeTool(
        "item_n_grep",
        "grep",
        { pattern: "retry|backoff", path: "src" },
        {
          total: 3,
          complete: true,
          hits: [
            { path: "src/checkout/api/pay.ts", lineNumber: 41, snippet: "  const retry = () => {" },
            { path: "src/checkout/api/pay.ts", lineNumber: 58, snippet: "    backoff(attempt);" },
            {
              path: "src/checkout/hooks/useRetryPayment.ts",
              lineNumber: 12,
              snippet: "export function useRetryPayment() {",
            },
          ],
        },
      ),
      narrativeTool(
        "item_n_patch",
        "apply_patch",
        {
          patch:
            "--- /dev/null\n+++ b/src/checkout/hooks/useRetryPayment.ts\n@@ -0,0 +1,3 @@\n+export function useRetryPayment() {\n+  return useMutation({ mutationFn: pay, retry: 2 });\n+}\n",
        },
        {
          changes: [
            {
              path: "src/checkout/hooks/useRetryPayment.ts",
              status: "added",
              hunks: 1,
            },
          ],
        } satisfies PatchResult,
      ),
      NARRATIVE_ANSWER_1,
      NARRATIVE_TURN_2,
      NARRATIVE_ANSWERED_QUESTION,
      NARRATIVE_COMPACTION,
      narrativeTool(
        "item_n_search",
        pluginTool("web_search"),
        { query: "stripe idempotency key retry" },
        {
          results: [
            {
              title: "Idempotent requests",
              url: "https://docs.stripe.com/api/idempotent_requests",
              snippet: "Keys expire after 24 hours; a replay returns the original response.",
            },
            {
              title: "Handling retries safely",
              url: "https://stripe.com/blog/idempotency",
              snippet: "Mint the key at the point the user commits, not at send time.",
            },
          ],
        },
      ),
      NARRATIVE_ANSWER_2,
      NARRATIVE_TURN_3,
      NARRATIVE_TOOL,
    ],
    requests: [approval(NARRATIVE_TOOL)],
  },
  "tool-tail": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:05.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      PROPOSE_SKILL_CALL,
      SKILL_RESOURCE_CALL,
      READ_TOOL_RESULT_CALL,
      STOP_SHELL_CALL,
      ASK_USER_CALL,
      RESPONSE,
    ],
  },

  "tool-skill-pages": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:06.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      LIST_SKILLS_CALL,
      ...SKILL_PAGE_CALLS,
      SKILL_RESOURCE_CALL,
      SKILL_RESOURCE_CONTINUED_CALL,
      READ_TOOL_RESULT_CALL,
      RESPONSE,
    ],
  },

  "tool-agentic": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:06.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      LIST_SKILLS_CALL,
      LOAD_SKILL_CALL,
      ENTER_PLAN_CALL,
      GET_GOAL_CALL,
      REPORT_GOAL_CALL,
      SCHEDULES_CALL,
      READ_SHELL_CALL,
      LSP_CALL,
      WORKSPACE_INSPECTION_CALL,
      RESPONSE,
    ],
  },

  "tool-remote": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:05.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      WEB_SEARCH_CALL,
      WEB_FETCH_CALL,
      WEB_BROWSE_MIDDLE_CALL,
      WEB_BROWSE_FINAL_CALL,
      HTTP_CALL,
      SCHEDULES_CALL,
      RESPONSE,
    ],
  },

  "tool-search": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:04.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      GLOB_CALL,
      PARTIAL_SEARCH,
      LITERAL_RECEIPT,
      MEMORY_CALL,
      TOOL_SEARCH_CALL,
      RESPONSE,
    ],
  },

  "tool-shells": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      SHELL_READ,
      SHELL_COMMAND,
      SHELL_PATCH,
      PATCH_NEW_FILE,
      SHELL_FAILED,
      SHELL_DENIED,
      RESPONSE,
    ],
  },

  "file-review": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      PATCH_NEW_FILE,
      {
        ...item("item_revised_edit"),
        kind: "tool",
        state: "settled",
        finishedAt: "2026-07-31T08:00:00.052Z",
        body: toolBody("edit", {
          arguments: {
            path: "runtime/internal/session/atomicity.md",
            old_string: "# Atomicity",
            new_string: "# Framework transactions",
          },
          editedArguments: {
            path: "runtime/internal/session/atomicity.md",
            old_string: "# Atomicity",
            new_string: "# Application transactions",
          },
          resolution: { at: CREATED_AT, decision: "allow", resolvedBy: "owner" },
          result: { replacements: 1 },
        }),
      },
      {
        ...item("item_add_line_break"),
        kind: "tool",
        state: "settled",
        finishedAt: "2026-07-31T08:00:00.056Z",
        body: toolBody("edit", {
          arguments: {
            path: "runtime/internal/session/atomicity.md",
            old_string: "Commit the receipt and the session together.",
            new_string: "Commit the receipt and the session together.\n",
          },
          result: { replacements: 1 },
        }),
      },
      SHELL_PATCH,
      {
        ...item("item_revised_patch"),
        kind: "tool",
        state: "settled",
        finishedAt: "2026-07-31T08:00:00.084Z",
        body: toolBody("apply_patch", {
          arguments: {
            patch:
              "--- a/docs/atomicity.md\n+++ b/docs/atomicity.md\n@@ -1 +1 @@\n-Commit once.\n+Retry until committed.\n",
          },
          editedArguments: {
            patch:
              "--- a/docs/atomicity.md\n+++ b/docs/atomicity.md\n@@ -1 +1 @@\n-Commit once.\n+Commit the receipt and session together.\n--- /dev/null\n+++ b/docs/recovery.md\n@@ -0,0 +1,2 @@\n+# Recovery\n+Return the stored receipt on retry.\n",
          },
          resolution: { at: CREATED_AT, decision: "allow", resolvedBy: "owner" },
          result: {
            changes: [
              { path: "docs/atomicity.md", status: "modified", hunks: 1 },
              { path: "docs/recovery.md", status: "added", hunks: 1 },
            ],
          } satisfies PatchResult,
        }),
      },
      SHELL_FAILED,
      SHELL_DENIED,
      RESPONSE,
    ],
  },

  "form-replies": {
    runs: [ROOT_RUN_ID, "run_route", "run_parcel"].map((id, index) =>
      run("finished", {
        id,
        createdAt: `2026-07-31T08:0${index}:00.000Z`,
        finishedAt: `2026-07-31T08:0${index}:09.000Z`,
        outcome: { kind: "completed" },
      }),
    ),
    items: [
      message("user", "item_delivery", "Compare pickup and courier delivery."),
      message("assistant", "item_options", ["```a2ui render", choices, "```"].join("\n")),
      message(
        "user",
        "item_delivery_request",
        interactionText(
          {
            action: "Review delivery",
            payloadJSON:
              '{"delivery":["pickup"],"city":["montreal"],"transport":["train","bike"],"extras":["notify"]}',
          },
          { runId: ROOT_RUN_ID, itemId: "item_options", blockId: "delivery" },
        ),
        "run_route",
      ),
      {
        ...WAVE_READ,
        ...item("item_parcel", "run_route"),
        body: toolBody("read", {
          arguments: { path: "deliveries/montréal.md" },
          result: "Pickup closes at 18:30.",
        }),
      },
      message(
        "assistant",
        "item_route_answer",
        "The train arrives at 16:10. Pickup closes at 18:30.",
        "run_route",
      ),
      message(
        "user",
        "item_parcel_request",
        interactionText(
          {
            action: "Check the pickup window",
            payloadJSON: `{
  "parcel": 9007199254740993,
  "note": "Hold until Friday",
  "time": "18:30",
  "notifications": ["email", "sms"],
  "counter": 12
}`,
          },
          { runId: "run_route", itemId: "item_parcel" },
        ),
        "run_parcel",
      ),
      message(
        "assistant",
        "item_parcel_answer",
        "The counter can hold your parcel until Friday at 18:30.",
        "run_parcel",
      ),
    ],
  },

  "genui-report": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:01.000Z",
        outcome: { kind: "completed" },
      }),
    ],
    items: [
      message("user", "item_genui_prompt", "Present the plugin delivery review as a report."),
      {
        ...WAVE_READ,
        body: toolBody("read", {
          arguments: { path: "plugins/genui/README.md" },
          result: "Package contents and component activation were verified.",
        }),
      },
      message("assistant", "item_genui_answer", GENUI_REPORT),
    ],
  },

  waves: {
    runs: [run("running")],
    items: [PROMPT, WAVE_READ, WAVE_GREP, WAVE_ANSWER_ONE, WAVE_PATCH, WAVE_ANSWER_TWO],
  },
};

export function arrivingApprovalSnapshot(): RuntimeAgentSessionSnapshot {
  const waiting = RUNTIME_AGENT_SESSION_SNAPSHOTS.waiting;
  return structuredClone({
    ...waiting,
    items: [...LONG_CONVERSATION.slice(0, -1), LONG_RESPONSE, ...waiting.items],
  });
}

/** Finish the delegated work while leaving the parent waiting for approval. */
export function delegatedApprovalSnapshot(): RuntimeAgentSessionSnapshot {
  const snapshot = structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS.delegated);
  snapshot.runs = snapshot.runs.map((value) => {
    if (value.id === ROOT_RUN_ID) return run("waiting", value);
    if (value.id === "run_nested") {
      return run("finished", {
        ...value,
        finishedAt: "2026-07-31T08:00:07.000Z",
        outcome: { kind: "completed" },
      });
    }
    return value;
  });
  const results: Record<string, unknown> = {
    item_nested_running: { total: 0, complete: true, hits: [] },
    item_nested_delegate: { reply: "No import skips a layer." },
  };
  snapshot.items = snapshot.items.map((value) =>
    value.body.type === "tool" && value.id in results
      ? {
          ...value,
          state: "settled",
          finishedAt: "2026-07-31T08:00:07.000Z",
          body: { ...value.body, resultRef: undefined, structured: results[value.id] },
        }
      : value,
  );
  return snapshot;
}

export function unresolvedEffects(items: readonly Item[]): Effect[] {
  return items.flatMap(({ body }) =>
    body.type === "tool" ? body.effects.filter((effect) => !effect.acknowledgedAt) : [],
  );
}

export function visualSessionSource(projectSession: RuntimeAgentSessionSnapshot["projectSession"]) {
  return {
    id: SESSION_ID,
    historyId: SCOPE.historyId,
    version: "visual_7",
    projectId: projectSession?.projectId,
    workspaceId: VISUAL_WORKSPACE_ID,
    isolated: false,
  };
}

export function projectRuntimeAgentSnapshot({
  projectSession,
  annotations,
  earlierPage,
  requests = [],
  inputs = [],
  runs,
  items,
  plan,
}: RuntimeAgentSessionSnapshot): AgentSessionSnapshot {
  const root = runs.findLast((r) => !r.parentRunId);
  const unresolved = unresolvedEffects(items);
  return {
    session: visualSessionSource(projectSession),
    currentRootId: root?.id ?? null,
    annotationCount: String(annotations?.length ?? 0),
    plan,
    inputs,
    requests,
    start:
      root && root.status !== "finished"
        ? { reason: "session_busy" }
        : unresolved.length
          ? { reason: "effect_unresolved" }
          : ACTION,
    unresolved,
    media: new Map(),
    beforeItems: earlierPage?.cursor,
    runs: runs.map((entry, i) => runtimeRun({ ...entry, ordinal: String(i + 1) })),
    items: items.map((value, index) => ({
      ...value,
      ordinal: String(index + 1 + (earlierPage?.items.length ?? 0)),
    })),
  };
}

export const VISUAL_LIVE_ITEMS: Partial<Record<VisualAgentState, Item[]>> = {
  running: [RUNNING_SET_PLAN, RUNNING_READ, RUNNING_TOOL, RUNNING_RESPONSE],
  "answer-opening": [RUNNING_SET_PLAN, RUNNING_READ, RUNNING_TOOL, OPENING_RESPONSE],
  steer: [RUNNING_READ, RUNNING_TOOL, RUNNING_RESPONSE],
  waves: [WAVE_LIVE_TOOL],
};
export const VISUAL_GOALS: Partial<Record<VisualAgentState, Omit<GoalReadModel, "author">>> = {
  running: {
    ...SCOPE,
    version: "1",
    goalId: "goal-visual-running",
    objective: "Get the desktop suite green on Linux without loosening any gate or skipping a test",
    status: "active",
    actions: { stop: true, resume: false, clear: false, revise: true, replace: true },
    createdAt: "2026-08-12T08:00:00Z",
  },
  terminal: {
    ...SCOPE,
    version: "1",
    goalId: "goal-visual-terminal",
    objective: "Get the desktop suite green on Linux",
    status: "paused",
    actions: { stop: false, resume: true, clear: true, revise: true, replace: true },
    createdAt: "2026-08-12T08:00:00Z",
  },
  canceled: {
    ...SCOPE,
    version: "1",
    goalId: "goal-visual-canceled",
    objective: "Get the desktop suite green on Linux",
    status: "blocked",
    actions: { stop: false, resume: true, clear: true, revise: true, replace: true },
    createdAt: "2026-08-12T08:00:00Z",
  },
  steer: {
    ...SCOPE,
    version: "1",
    goalId: "goal-visual-steer",
    objective: "Get the desktop suite green on Linux",
    status: "completing",
    actions: { stop: false, resume: false, clear: false, revise: false, replace: false },
    createdAt: "2026-08-12T08:00:00Z",
  },
};

export const VISUAL_SESSION_ID = SESSION_ID;

export const VISUAL_ROOT_RUN_ID = ROOT_RUN_ID;
