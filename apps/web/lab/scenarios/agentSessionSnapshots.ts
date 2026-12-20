import type { Citation, ToolID } from "@flame/runtime-client/wire";
import {
  type Item,
  type PendingInterruptSet,
  type RunCapabilities,
  type RunEvent,
  type RunRef,
  type StreamEvent,
} from "@flame/runtime-client";
import { type AgentEventEnvelope } from "@/features/agent/public/events";
import {
  runtimeAgentEvent,
  runtimeItem,
  runtimeRunFact,
} from "@/features/agent/adapters/runtimeAgentFacts";
import { type AgentSessionSnapshot } from "@/features/agent/application/runtimeGateway";
import { BUILTIN_TOOL_NAMES } from "@/foundation/protocolValues.generated";
import { toolPresentationForName as builtinPresentation } from "@/test/toolCategory.generated";
import { type GoalReadModel } from "@/features/goal/application/goalReadModel";
import { VISUAL_CONTEXT_TOKENS, VISUAL_COMPONENT_INSTALLATION } from "./agentFixtureFacts";
import { GENUI_REPORT } from "./genuiReport";
import WEB_PAGES from "./web-pages.json" with { type: "json" };
import { type VisualAgentState } from "./agentFixtureStates";
export { VISUAL_AGENT_STATES, type VisualAgentState } from "./agentFixtureStates";

function installedSource(server: string, name: string) {
  const source: ToolID = {
    origin: "mcp",
    name,
    serverId: `installation:${VISUAL_COMPONENT_INSTALLATION}:${server}`,
    version: "mcp/1",
    fingerprint: "1".repeat(64),
  };
  return { modelName: `${server}_${name}`, source };
}

const recordedTools = [
  installedSource("web", "search"),
  installedSource("web", "read_page"),
  installedSource("web", "fetch"),
  installedSource("web", "request"),
  installedSource("memory", "search"),
  installedSource("codeintel", "lsp"),
];

function toolPresentationForName(name: string) {
  const builtin = BUILTIN_TOOL_NAMES.find((value) => name === value);
  const source: ToolID | undefined = builtin
    ? { origin: "builtin", name: builtin, version: "builtin/1", fingerprint: "2".repeat(64) }
    : recordedTools.find((tool) => tool.modelName === name)?.source;
  return { ...builtinPresentation(name), source };
}

const SESSION_ID = "ses_visual";

const ROOT_RUN_ID = "run_root";

const CREATED_AT = "2026-07-31T08:00:00.000Z";

const RUN_PROVIDER = "openai";

const RUN_MODEL = "gpt-5.6-sol";

const METRICS = {
  steps: 4,
  activeDurationMillis: 12_000,
  usage: { inputTokens: 96_000, outputTokens: 3_100, cacheReadTokens: 64_000 },
};

const PROFILE: RunCapabilities = {
  interruptTypes: ["approval"],
  requiredFeatures: ["childRuns"],
};

export type RuntimeAgentSessionSnapshot = Omit<
  AgentSessionSnapshot,
  "items" | "pendingInterruptSets" | "runs" | "historyId"
> & {
  items: Item[];
  pendingInterruptSets: PendingInterruptSet[];
  runs: RunRef[];
  earlierPage?: { cursor: string; items: Item[] };
};

const SAFETY_CLASS: Record<string, "safe" | "write" | "exec" | "network"> = {
  read: "safe",
  grep: "safe",
  glob: "safe",
  codeintel_lsp: "exec",
  inspect_workspace: "safe",
  read_shell_output: "safe",
  schedules_list: "exec",
  list_skills: "safe",
  load_skill: "safe",
  read_skill_resource: "safe",
  propose_skill: "safe",
  memory_search: "safe",
  search_tools: "safe",
  read_tool_result: "safe",
  ask_user: "safe",
  enter_plan_mode: "safe",
  set_plan: "safe",
  delegate_task: "safe",
  get_goal: "safe",
  report_goal_outcome: "safe",
  apply_patch: "write",
  shell: "exec",
  stop_shell: "exec",
  web_search: "exec",
  web_fetch: "exec",
  web_read_page: "exec",
  web_request: "exec",
};

function safetyClassOf(name: string): "safe" | "write" | "exec" | "network" {
  const safetyClass = SAFETY_CLASS[name];
  if (safetyClass === undefined) {
    throw new Error(`no Runtime safety class recorded for the tool '${name}'`);
  }
  return safetyClass;
}

function run(status: RunRef["status"], patch: Partial<RunRef> = {}): RunRef {
  return {
    id: ROOT_RUN_ID,
    sessionId: SESSION_ID,
    status,
    createdAt: CREATED_AT,
    metrics: METRICS,
    capabilities: PROFILE,
    provider: RUN_PROVIDER,
    model: RUN_MODEL,
    ...(status === "running" ? { activeSegmentId: "seg_root" } : {}),
    ...patch,
  };
}

function message(
  type: "userMessage" | "agentMessage",
  id: string,
  text: string,
  runId = ROOT_RUN_ID,
  phase: "commentary" | "finalAnswer" = "finalAnswer",
): Item {
  const facts = {
    id,
    runId,
    status: "completed" as const,
    createdAt: CREATED_AT,
  };
  const blocks = [{ type: "text" as const, text }];
  return type === "agentMessage"
    ? { type, phase, content: blocks, ...facts }
    : { type, inputOrigin: "opening", input: blocks, ...facts };
}

const NOTES_CITATIONS: Citation[] = [
  {
    source: { kind: "uri", value: "https://www.rfc-editor.org/rfc/rfc9110#section-9.2.2" },
    title: "RFC 9110 · Idempotent methods",
    quote:
      "A request method is considered idempotent if the intended effect on the server of multiple identical requests with that method is the same as the effect for a single such request.",
  },
  {
    source: { kind: "file", value: "runtime/internal/domain/run/run.go" },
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
  { source: { kind: "document", value: "Runtime recovery notes (draft)" } },
  {
    source: { kind: "file", value: "docs/architecture/transactions.md" },
    title: "Transaction ownership",
    quote: "Application owns the transaction boundary; the framework never opens one.",
  },
  { source: { kind: "uri", value: "https://sqlite.org/wal.html" }, title: "Write-Ahead Logging" },
];

function cited(item: Item, citations: Citation[]): Item {
  if (item.type !== "agentMessage") return item;
  return {
    ...item,
    content: item.content?.map((block) =>
      block.type === "text" ? { ...block, citations } : block,
    ),
  };
}

const PROMPT = message(
  "userMessage",
  "item_prompt",
  "Review the Runtime boundary and keep application-owned atomicity out of the Agent Framework.",
);

const RESPONSE = message(
  "agentMessage",
  "item_response",
  "The boundary is clean: the framework exposes execution primitives, while the application owns persistence, idempotency, and transaction policy.",
);

const COMMENTARY_RESPONSE = message(
  "agentMessage",
  "item_response",
  "The boundary is clean: the framework exposes execution primitives, while the application owns persistence, idempotency, and transaction policy.",
  ROOT_RUN_ID,
  "commentary",
);

const RUNNING_RESPONSE: Item = {
  type: "agentMessage",
  id: "item_running_response",
  runId: ROOT_RUN_ID,
  status: "running",
  createdAt: CREATED_AT,
  content: [{ type: "text", text: "I’m tracing the ownership boundary and verifying" }],
};

const OPENING_RESPONSE = {
  type: "agentMessage",
  id: "item_running_response",
  runId: ROOT_RUN_ID,
  status: "running",
  createdAt: CREATED_AT,
  content: [],
} satisfies Item;

const RUNNING_REASONING = {
  type: "reasoning",
  id: "item_reasoning",
  runId: ROOT_RUN_ID,
  status: "running",
  createdAt: CREATED_AT,
  text: [
    "The framework must expose execution capability without knowing the application’s persistence records.",
    "That boundary is the whole reason a Run can be replayed: the framework owns the step, the application owns what a step MEANT.",
    "If the framework knew about records it would have to know about transactions, and then about idempotency keys, and then it would be the application.",
    "So the seam is drawn where the knowledge stops rather than where the call stack happens to be.",
    "Which leaves one question open — who decides a step is finished — and the answer has to be the side that can durably say so.",
    "A step the framework calls finished is a claim; a step the application has written down is a fact, and only the second one survives a restart.",
    "So the protocol carries the claim and the store carries the fact, and recovery is the act of reconciling the two in that order.",
    "Everything else in this boundary follows from that ordering, including why an interrupt has to be durable before it is acknowledged.",
    "Which also settles the compaction question: a summary is application material, so the framework may ask for one but must never assume it happened.",
    "The same reasoning applies to a Goal, whose lifecycle is a durable fact and whose progress is a claim.",
    "A Plan is the same shape one level down: its steps are claims the model makes, and only the Runtime can mark one done because only the Runtime watched it happen.",
    "That is also why a steer arrives as an item rather than as an edit — an edit would rewrite a fact, and an item adds one.",
  ].join(" "),
} satisfies Item;

const RUNNING_SET_PLAN: Item = {
  type: "toolCall",
  safetyClass: "safe",
  id: "item_running_set_plan",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 12,
  finishedAt: "2026-07-31T08:00:00.012Z",
  tool: {
    name: "set_plan",
    ...toolPresentationForName("set_plan"),
    arguments: {
      steps: ["Verify boundary ownership", "Review visual evidence", "Run quality gates"],
    },
  },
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
  type: "toolCall",
  safetyClass: "safe",
  id: "item_running_read",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 36,
  finishedAt: "2026-07-31T08:00:00.036Z",
  tool: {
    name: "read",
    ...toolPresentationForName("read"),
    arguments: {
      path: "/Users/visual/scope/runtime/internal/session/atomicity_and_idempotency.go",
    },
    result: READ_STORE_RESULT,
  },
};

const RUNNING_TOOL = {
  type: "toolCall",
  safetyClass: "safe",
  id: "item_running_tool",
  runId: ROOT_RUN_ID,
  status: "running",
  startedAt: CREATED_AT,
  tool: {
    name: "grep",
    ...toolPresentationForName("grep"),
    arguments: {
      pattern: "idempotency|atomicity",
      path: "runtime",
    },
  },
} satisfies Item;

const PENDING_APPROVAL_TOOL: Item = {
  type: "toolCall",
  safetyClass: "exec",
  id: "item_approval",
  runId: ROOT_RUN_ID,
  status: "running",
  startedAt: CREATED_AT,
  tool: {
    name: "shell",
    ...toolPresentationForName("shell"),
    arguments: {
      description: "Run the race detector",
      command: "go test -race ./...",
    },
  },
};

function settledTool(
  id: string,
  name: string,
  args: Record<string, unknown>,
  result: unknown,
): Item {
  return {
    type: "toolCall",
    safetyClass: safetyClassOf(name),
    id,
    runId: ROOT_RUN_ID,
    status: "completed",
    startedAt: CREATED_AT,
    durationMillis: 120,
    finishedAt: "2026-07-31T08:00:00.120Z",
    tool: { name, ...toolPresentationForName(name), arguments: args, result },
  };
}

const GLOB_CALL = settledTool(
  "item_search_glob",
  "glob",
  { pattern: "runtime/**/*_test.go" },
  JSON.stringify({
    hits: [
      { path: "runtime/internal/session/store_test.go" },
      { path: "runtime/internal/session/atomicity_test.go" },
      { path: "runtime/internal/run/segment_test.go" },
    ],
  }),
);

const MEMORY_CALL = settledTool(
  "item_search_memory",
  "memory_search",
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
  JSON.stringify({
    names: ["schedules_list", "schedules_create"],
    message: [
      "Available on the next step:",
      "  - schedules_list: List scheduled tasks with their instructions, timing and next run.",
      "  - schedules_create: Schedule a recurring task that starts a new agent session on each run.",
    ].join("\n"),
  }),
);

const WEB_SEARCH_CALL = settledTool(
  "item_remote_web_search",
  "web_search",
  { query: "sqlite wal checkpoint starvation" },
  JSON.stringify({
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
  }),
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
  "web_fetch",
  { url: WEB_PAGE_FIRST.url, format: "markdown" },
  JSON.stringify(WEB_PAGE_FIRST),
);

const WEB_BROWSE_MIDDLE_CALL = settledTool(
  "item_remote_web_browse_middle",
  "web_read_page",
  { snapshot_id: WEB_PAGE_FIRST.snapshot_id, offset: 8192, limit: 128 },
  JSON.stringify(WEB_PAGE_MIDDLE),
);

const WEB_BROWSE_FINAL_CALL = settledTool(
  "item_remote_web_browse_final",
  "web_read_page",
  { snapshot_id: WEB_PAGE_FIRST.snapshot_id, offset: 8320, limit: 8192 },
  JSON.stringify(WEB_PAGE_FINAL),
);

const HTTP_CALL = settledTool(
  "item_remote_http",
  "web_request",
  { method: "GET", url: "http://127.0.0.1:17171/health/ready" },
  JSON.stringify({
    status: 200,
    duration: "12ms",
    truncated: false,
    headers: {
      "content-type": [{ encoding: "utf8", data: "text/plain" }],
      "cache-control": [{ encoding: "utf8", data: "no-store" }],
      "x-proof": [{ encoding: "utf8", data: "header" }],
    },
    body: { encoding: "utf8", data: 'x-proof: body\n{"ready":true,"database":"open"}' },
  }),
);

const SCHEDULES_CALL = settledTool(
  "item_remote_schedules",
  "schedules_list",
  {},
  JSON.stringify({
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
  }),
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
  JSON.stringify({
    goal: {
      objective: "Keep application-owned atomicity out of the Agent Framework.",
      status: "active",
    },
  }),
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
  [
    "waiting for the build to settle",
    "ok  \tgithub.com/Tangerg/flame/runtime/internal/run\t2.104s",
  ].join("\n"),
);

const LSP_CALL = settledTool(
  "item_agentic_lsp",
  "codeintel_lsp",
  { operation: "references", path: "runtime/internal/session/store.go", line: 214, character: 6 },
  [
    "runtime/internal/session/store.go:214:6",
    "runtime/internal/session/atomicity.go:88:14",
    "runtime/internal/run/segment.go:41:9",
  ].join("\n"),
);

const WORKSPACE_INSPECTION_CALL = settledTool(
  "item_agentic_inspect_workspace",
  "inspect_workspace",
  {
    workspace: {
      root: `/Users/visual/Flame workspaces/${"application-boundary-".repeat(12)}review`,
      include: ["runtime/internal/session/**", "apps/web/src/**"],
    },
    checks: ["ownership", "dependency-direction"],
    notes: "Keep <component> tags and source paths as literal text.",
  },
  JSON.stringify({
    summary: { status: "reviewed", files: 24 },
    files: Array.from({ length: 24 }, (_, index) => ({
      path: `runtime/internal/session/state_${index + 1}.go`,
      status: "reviewed",
    })),
  }),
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
  type: "toolCall",
  safetyClass: "safe",
  id: "item_shells_read",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 42,
  finishedAt: "2026-07-31T08:00:00.042Z",
  tool: {
    name: "read",
    ...toolPresentationForName("read"),
    arguments: { path: "runtime/internal/session/store.go" },
    result: READ_STORE_RESULT,
  },
};

const SHELL_COMMAND: Item = {
  type: "toolCall",
  safetyClass: "exec",
  id: "item_shells_command",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 8400,
  finishedAt: "2026-07-31T08:00:08.400Z",
  tool: {
    name: "shell",
    ...toolPresentationForName("shell"),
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
  },
};

// Abbreviated patch inputs have no parseable line counts; these captured
// receipts retain the Runtime presenter's explicit zero counts.
const PATCH_NEW_FILE: Item = {
  type: "toolCall",
  safetyClass: "write",
  id: "item_shells_write",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 40,
  finishedAt: "2026-07-31T08:00:00.040Z",
  tool: {
    name: "apply_patch",
    ...toolPresentationForName("apply_patch"),
    arguments: { patch: "*** Begin Patch\n*** Add File: atomicity.md\n…\n*** End Patch" },
    result: {
      changes: [
        { path: "runtime/internal/session/atomicity.md", status: "added", added: 0, removed: 0 },
      ],
    },
  },
};

const SHELL_FAILED: Item = {
  type: "toolCall",
  safetyClass: "write",
  id: "item_shells_failed",
  runId: ROOT_RUN_ID,
  status: "incomplete",
  startedAt: CREATED_AT,
  durationMillis: 120,
  finishedAt: "2026-07-31T08:00:00.120Z",
  tool: {
    name: "apply_patch",
    ...toolPresentationForName("apply_patch"),
    arguments: { patch: "*** Begin Patch\n…\n*** End Patch" },
  },
  error: { type: "tool_rejected", detail: "store.go changed on disk after it was read." },
};

const SHELL_PATCH: Item = {
  type: "toolCall",
  safetyClass: "write",
  id: "item_shells_edit",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 64,
  finishedAt: "2026-07-31T08:00:00.064Z",
  tool: {
    name: "apply_patch",
    ...toolPresentationForName("apply_patch"),
    arguments: { patch: "*** Begin Patch\n…\n*** End Patch" },
    result: {
      changes: [
        {
          path: "/Users/visual/scope/apps/web/src/features/chat/tools/application/specialisedPreviewProjections.ts",
          status: "modified",
          added: 0,
          removed: 0,
        },
        {
          path: "runtime/internal/session/atomicity_and_idempotency.go",
          status: "moved",
          from: "runtime/internal/session/store_atomicity.go",
          added: 0,
          removed: 0,
        },
        {
          path: "runtime/internal/session/legacy_store_shim.go",
          status: "deleted",
          added: 0,
          removed: 0,
        },
      ],
    },
  },
};

const SHELL_DENIED: Item = {
  type: "toolCall",
  safetyClass: "write",
  id: "item_shells_denied",
  runId: ROOT_RUN_ID,
  status: "incomplete",
  startedAt: CREATED_AT,
  durationMillis: 15,
  finishedAt: "2026-07-31T08:00:00.015Z",
  tool: {
    name: "apply_patch",
    ...toolPresentationForName("apply_patch"),
    arguments: { patch: "*** Begin Patch\n…\n*** End Patch" },
  },
  approvalDecision: "deny",
  error: { type: "tool_rejected" },
};

const WAVE_REASONING_ONE: Item = {
  type: "reasoning",
  id: "item_w_reason_1",
  runId: ROOT_RUN_ID,
  status: "completed",
  createdAt: CREATED_AT,
  text: "Find where the boundary is enforced before changing anything.",
};

const WAVE_READ: Item = {
  type: "toolCall",
  safetyClass: "safe",
  id: "item_w_read",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 31,
  finishedAt: "2026-07-31T08:00:00.031Z",
  tool: {
    name: "read",
    ...toolPresentationForName("read"),
    arguments: { path: "runtime/internal/session/store.go" },
    result: READ_STORE_RESULT,
  },
};

const WAVE_GREP: Item = {
  type: "toolCall",
  safetyClass: "safe",
  id: "item_w_grep",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 88,
  finishedAt: "2026-07-31T08:00:00.088Z",
  tool: {
    name: "grep",
    ...toolPresentationForName("grep"),
    arguments: { pattern: "RunInTx", path: "runtime" },
    result: {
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
  },
};

const WAVE_ANSWER_ONE = message(
  "agentMessage",
  "item_w_answer_1",
  "The transaction seam is `RunInTx`, and every store call already goes through it.",
  ROOT_RUN_ID,
  "commentary",
);

const WAVE_REASONING_TWO: Item = {
  type: "reasoning",
  id: "item_w_reason_2",
  runId: ROOT_RUN_ID,
  status: "completed",
  createdAt: CREATED_AT,
  text: "So the change is one call site, plus a test that proves the rollback.",
};

const WAVE_PATCH: Item = {
  type: "toolCall",
  safetyClass: "write",
  id: "item_w_edit",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: CREATED_AT,
  durationMillis: 57,
  finishedAt: "2026-07-31T08:00:00.057Z",
  tool: {
    name: "apply_patch",
    ...toolPresentationForName("apply_patch"),
    arguments: { patch: "*** Begin Patch\n…\n*** End Patch" },
    result: {
      changes: [
        { path: "runtime/internal/session/store.go", status: "modified", added: 0, removed: 0 },
      ],
    },
  },
};

const WAVE_ANSWER_TWO = message(
  "agentMessage",
  "item_w_answer_2",
  "Done — the write now rolls back with the transaction.",
  ROOT_RUN_ID,
  "commentary",
);

const WAVE_LIVE_REASONING: Item = {
  type: "reasoning",
  id: "item_w_reason_3",
  runId: ROOT_RUN_ID,
  status: "running",
  createdAt: CREATED_AT,
  text: "Now check whether the test suite covers the rollback path.",
};

const WAVE_LIVE_TOOL: Item = {
  type: "toolCall",
  safetyClass: "exec",
  id: "item_w_live",
  runId: ROOT_RUN_ID,
  status: "running",
  startedAt: CREATED_AT,
  tool: {
    name: "shell",
    ...toolPresentationForName("shell"),
    arguments: {
      description: "Run the session suite",
      command: "go test ./internal/session/...",
    },
  },
};

interface TailFrame {
  index: number;
  event: StreamEvent;
}

function tail(index: number, event: StreamEvent): TailFrame {
  return { index, event };
}

function recordedRunEvent(index: number, event: StreamEvent): RunEvent {
  return {
    event,
    eventId: `event_visual_${index}`,
    runId: ROOT_RUN_ID,
    segmentId: "seg_root",
    timestamp: CREATED_AT,
  };
}

function tailEvent(index: number, event: StreamEvent): AgentEventEnvelope {
  return runtimeAgentEvent(recordedRunEvent(index, event));
}

export function evidenceTimeline(searchArrivesLater: boolean) {
  const searching = recordedRunEvent(3, { type: "item.started", item: RUNNING_TOOL });
  const searchDone = recordedRunEvent(4, {
    type: "item.completed",
    item: {
      ...RUNNING_TOOL,
      status: "completed",
      finishedAt: CREATED_AT,
      tool: { ...RUNNING_TOOL.tool, result: { matches: [] } },
    },
  });
  const answer = "The recorded source confirms where the session store commits.";
  return {
    initial: [
      tailEvent(1, { type: "item.completed", item: { ...RUNNING_REASONING, status: "completed" } }),
      tailEvent(2, { type: "item.completed", item: RUNNING_READ }),
      ...(searchArrivesLater ? [] : [runtimeAgentEvent(searching)]),
    ],
    updates: [
      ...(searchArrivesLater ? [[searching]] : []),
      [searchDone],
      [
        recordedRunEvent(5, { type: "item.started", item: OPENING_RESPONSE }),
        recordedRunEvent(6, {
          type: "item.delta",
          itemId: OPENING_RESPONSE.id,
          delta: { type: "content", text: answer },
        }),
      ],
      [
        recordedRunEvent(7, {
          type: "item.completed",
          item: {
            ...OPENING_RESPONSE,
            status: "completed",
            content: [{ type: "text", text: answer }],
          },
        }),
        recordedRunEvent(8, {
          type: "segment.finished",
          run: run("finished", {
            finishedAt: CREATED_AT,
            outcome: { unresolved: [], kind: "completed" },
          }),
        }),
      ],
    ],
  };
}

const NEXT_RUN_ID = "run_next";

const NEXT_SEGMENT_ID = "seg_next";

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
  segmentId: string,
  phase: "commentary" | "finalAnswer",
  createdAt: string,
) {
  const started = {
    type: "agentMessage",
    id,
    runId,
    status: "running",
    createdAt,
    content: [],
  } satisfies Item;
  const completed: Item = {
    ...started,
    phase,
    status: "completed",
    content: [{ type: "text", text: STREAMED_REPLY_MARKDOWN }],
  };
  const event = (index: number, streamed: StreamEvent): RunEvent => ({
    event: streamed,
    eventId: `event_stream_${index}`,
    runId,
    segmentId,
    timestamp: createdAt,
  });
  const chunks: string[] = [];
  const sizes = [4, 2, 5, 84, 12, 37];
  for (let offset = 0; offset < STREAMED_REPLY_MARKDOWN.length;) {
    const length = sizes[chunks.length % sizes.length]!;
    chunks.push(STREAMED_REPLY_MARKDOWN.slice(offset, offset + length));
    offset += length;
  }
  return {
    completed,
    event,
    updates: [
      [event(0, { type: "item.started", item: started })],
      ...chunks.map((text, index) => [
        event(index + 1, { type: "item.delta", itemId: id, delta: { type: "content", text } }),
      ]),
      [event(chunks.length + 1, { type: "item.completed", item: completed })],
    ],
  };
}

export interface StreamedTimeline {
  before: { runs: RunRef[]; items: Item[] };
  updates: RunEvent[][];
  after: { runs: RunRef[]; items: Item[] };
}

// The next turn answers in full while the previous answer stays readable above it.
export function streamedReplyTimeline(): StreamedTimeline {
  const stream = streamedMessage(
    "item_next_reply",
    NEXT_RUN_ID,
    NEXT_SEGMENT_ID,
    "finalAnswer",
    NEXT_CREATED_AT,
  );
  const finished = run("finished", {
    id: NEXT_RUN_ID,
    createdAt: NEXT_CREATED_AT,
    finishedAt: "2026-07-31T08:01:20.000Z",
    outcome: { unresolved: [], kind: "completed" },
  });
  const last = stream.updates.at(-1) ?? [];
  return {
    before: {
      runs: [
        run("running", {
          id: NEXT_RUN_ID,
          createdAt: NEXT_CREATED_AT,
          activeSegmentId: NEXT_SEGMENT_ID,
        }),
      ],
      items: [
        message(
          "userMessage",
          "item_next_prompt",
          "Now sketch the restart path, with the code and the order of owners.",
          NEXT_RUN_ID,
        ),
      ],
    },
    updates: [
      ...stream.updates.slice(0, -1),
      [...last, stream.event(stream.updates.length, { type: "segment.finished", run: finished })],
    ],
    after: { runs: [finished], items: [stream.completed] },
  };
}

// The root narrates while its delegated tasks keep running beside it.
export function streamedNarrationTimeline(): StreamedTimeline {
  const stream = streamedMessage(
    "item_root_narration",
    ROOT_RUN_ID,
    "seg_root",
    "commentary",
    "2026-07-31T08:00:30.000Z",
  );
  return {
    before: { runs: [], items: [] },
    updates: stream.updates,
    after: { runs: [], items: [stream.completed] },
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
  "| `runs.start` | `runId`, `segmentId`, `userItemId` |",
  "| `sessions.snapshot` | `runs`, `items`, `interrupts` |",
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

const LONG_RESPONSE = message("agentMessage", "item_long_response", LONG_RESPONSE_MARKDOWN);

// Enough exchanges that most rows sit outside the transcript reader's render window.
const LONG_CONVERSATION = Array.from({ length: 40 }, (_, index) => {
  const turn = index + 1;
  return [
    message("userMessage", `item_conversation_prompt_${turn}`, `Question ${turn}: what changed?`),
    message(
      "agentMessage",
      `item_conversation_answer_${turn}`,
      [
        `Checkpoint ${turn} records the change as marker${turn}.`,
        "",
        "The reader keeps this paragraph long enough to give every answer a realistic height,",
        "so the conversation extends far beyond one viewport and its render window.",
      ].join("\n"),
    ),
  ];
}).flat();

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

const CALLOUT_RESPONSE = message("agentMessage", "item_callout_response", CALLOUT_MARKDOWN);

const MATH_RESPONSE = message(
  "agentMessage",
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
  "userMessage",
  "item_n_ask1",
  "Pull the retry logic out of checkout into its own hook, run the tests, then show me the tradeoffs.",
);

const NARRATIVE_REASONING: Item = {
  type: "reasoning",
  id: "item_n_reasoning",
  runId: ROOT_RUN_ID,
  status: "completed",
  createdAt: "2026-07-31T08:01:00.000Z",
  text: "The retry loop is inlined in handleSubmit with a hardcoded ceiling and no backoff. Extracting it has two hazards: the idempotency key has to survive the whole retry cycle, and the component may unmount mid-flight.",
};

function narrativeTool(
  id: string,
  name: string,
  args: Record<string, unknown>,
  result?: unknown,
): Item {
  return {
    type: "toolCall",
    id,
    runId: ROOT_RUN_ID,
    status: "completed",
    startedAt: "2026-07-31T08:01:04.000Z",
    durationMillis: 120,
    finishedAt: "2026-07-31T08:01:04.120Z",
    safetyClass: safetyClassOf(name),
    tool: {
      name,
      ...toolPresentationForName(name),
      arguments: args,
      ...(result === undefined ? {} : { result }),
    },
  };
}

const NARRATIVE_ANSWER_1 = message(
  "agentMessage",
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
  "userMessage",
  "item_n_ask2",
  "There are still a few double charges in production. Check the errors and give me two fixes.",
);

const NARRATIVE_ANSWER_2 = message(
  "agentMessage",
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
  "userMessage",
  "item_n_ask3",
  "Go with the first one, and add a regression test for the refresh case.",
);

const CANCELED_QUESTION: Item = {
  type: "question",
  id: "item_canceled_question",
  runId: ROOT_RUN_ID,
  status: "completed",
  createdAt: "2026-07-31T08:00:08.000Z",
  question: {
    fields: [{ type: "text", header: "Scope", prompt: "Should the review cover the CLI too?" }],
  },
};

const NARRATIVE_ANSWERED_QUESTION: Item = {
  type: "question",
  id: "item_n_question",
  runId: ROOT_RUN_ID,
  status: "completed",
  createdAt: "2026-07-31T08:01:30.000Z",
  question: {
    fields: [
      {
        type: "choice",
        header: "Key lifetime",
        prompt: "Where should the idempotency key be minted?",
        options: [
          { label: "At checkout", description: "One key per order, persisted with it." },
          { label: "At send time", description: "A new key on every attempt." },
        ],
      },
      {
        type: "text",
        header: "Rollout",
        prompt: "Anything to hold back?",
      },
    ],
    answers: [["At checkout"], ["Ship behind the existing payments flag."]],
  },
};

const NARRATIVE_COMPACTION: Item = {
  type: "compaction",
  id: "item_n_compaction",
  runId: ROOT_RUN_ID,
  status: "completed",
  createdAt: "2026-07-31T08:02:00.000Z",
  droppedMessages: 34,
  summary: "Earlier tool output folded into a summary.",
};

const BASE: RuntimeAgentSessionSnapshot = {
  runs: [],
  items: [],
  pendingInterruptSets: [],
};

const FANOUT_OUTCOMES: ReadonlyArray<{ id: string; summary: string; outcome: RunRef["outcome"] }> =
  [
    {
      id: "run_fan_ok",
      summary: "Check the module graph",
      outcome: { unresolved: [], kind: "completed" },
    },
    {
      id: "run_fan_err",
      summary: "Rebuild the provider fixtures",
      outcome: {
        unresolved: [],
        kind: "failed",
        problem: {
          code: "tool_failed",
          recovery: "review",
          message: "The fixture generator exited 1.",
        },
      },
    },
    {
      id: "run_fan_canceled",
      summary: "Survey the CLI surface",
      outcome: {
        unresolved: [],
        kind: "canceled",
        detail: "Stopped once the answer was already known.",
      },
    },
    {
      id: "run_fan_trace",
      summary: "Trace every call path",
      outcome: { unresolved: [], kind: "canceled", detail: "The user canceled this delegation." },
    },
  ];

const FANOUT_RUNS: RunRef[] = FANOUT_OUTCOMES.map((fan, index) => ({
  id: fan.id,
  sessionId: SESSION_ID,
  status: "finished",
  createdAt: "2026-07-31T08:00:07.000Z",
  finishedAt: `2026-07-31T08:00:${String(8 + index).padStart(2, "0")}.000Z`,
  outcome: fan.outcome,
  metrics: { steps: 2 + index, activeDurationMillis: 4_000 },
  provider: RUN_PROVIDER,
  model: RUN_MODEL,
  parentRunId: ROOT_RUN_ID,
  rootRunId: ROOT_RUN_ID,
  spawnedByItemId: "item_fanout",
}));

const FANOUT_DELEGATE: Item = {
  type: "toolCall",
  id: "item_fanout",
  runId: ROOT_RUN_ID,
  status: "completed",
  startedAt: "2026-07-31T08:00:07.000Z",
  durationMillis: 5_000,
  finishedAt: "2026-07-31T08:00:12.000Z",
  safetyClass: "safe",
  tool: {
    name: "delegate_task",
    ...toolPresentationForName("delegate_task"),
    arguments: {
      summary: "Audit persistence boundaries across Runtime, Framework and delegated agents",
      instructions: "…",
    },
  },
};

export const RUNTIME_AGENT_SESSION_SNAPSHOTS: Readonly<
  Record<VisualAgentState, RuntimeAgentSessionSnapshot>
> = {
  empty: BASE,
  "runtime-down": BASE,
  "new-session": BASE,
  idle: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, RESPONSE],
    pendingInterruptSets: [],
  },
  "history-paged": {
    runs: [
      run("finished", { finishedAt: CREATED_AT, outcome: { unresolved: [], kind: "completed" } }),
    ],
    items: [RESPONSE],
    pendingInterruptSets: [],
    earlierPage: { cursor: "visual-earlier-page", items: [PROMPT] },
  },
  "answer-opening": {
    runs: [run("running")],
    items: [PROMPT],
    pendingInterruptSets: [],
    plan: {
      version: "visual-3",
      steps: [
        { id: "step_boundary", text: "Verify boundary ownership", status: "done" },
        { id: "step_visual", text: "Review visual evidence", status: "active" },
        { id: "step_gates", text: "Run quality gates", status: "pending" },
      ],
    },
  },
  running: {
    runs: [run("running")],
    items: [PROMPT],
    pendingInterruptSets: [],
    plan: {
      version: "visual-3",
      steps: [
        { id: "step_boundary", text: "Verify boundary ownership", status: "done" },
        { id: "step_visual", text: "Review visual evidence", status: "active" },
        { id: "step_gates", text: "Run quality gates", status: "pending" },
      ],
    },
  },
  steer: {
    runs: [run("running")],
    items: [PROMPT],
    pendingInterruptSets: [],
    plan: {
      version: "visual-3",
      steps: [
        { id: "step_boundary", text: "Verify boundary ownership", status: "done" },
        { id: "step_visual", text: "Review visual evidence", status: "active" },
        { id: "step_gates", text: "Run quality gates", status: "pending" },
      ],
    },
  },
  waiting: {
    runs: [run("waiting")],
    items: [PROMPT, COMMENTARY_RESPONSE, PENDING_APPROVAL_TOOL],
    pendingInterruptSets: [
      {
        rootRunId: ROOT_RUN_ID,
        sessionId: SESSION_ID,
        createdAt: "2026-07-31T08:00:09.000Z",
        interrupts: [
          {
            type: "approval",
            itemId: "item_approval",
            runId: ROOT_RUN_ID,
            payload: {
              tool: {
                name: "shell",
                ...toolPresentationForName("shell"),
                arguments: {
                  description: "Run the race detector",
                  command: "go test -race ./...",
                },
              },
              cause: "workspaceCommand",
              risk: "high",
            },
          },
        ],
      },
    ],
  },
  "question-multi": {
    runs: [run("waiting")],
    items: [PROMPT, COMMENTARY_RESPONSE],
    pendingInterruptSets: [
      {
        rootRunId: ROOT_RUN_ID,
        sessionId: SESSION_ID,
        createdAt: "2026-07-31T08:00:09.000Z",
        interrupts: [
          {
            type: "question",
            itemId: "item_question_multi",
            runId: ROOT_RUN_ID,
            payload: {
              question: {
                fields: [
                  {
                    type: "choice",
                    multiple: true,
                    allowCustom: true,
                    header: "Gates",
                    prompt: "Which gates should run before the release?",
                    options: [
                      {
                        label: "Race detector",
                        description: "Exercise concurrency and cancellation paths.",
                        preview: "go test -race ./...",
                      },
                      {
                        label: "Visual suite",
                        description: "Verify light, dark, long-content, and HITL states.",
                        preview: "npm run test:visual",
                      },
                      {
                        label: "Conformance",
                        description: "Replay the canonical wire samples against the schema.",
                        preview: "npm run check:api-consumers",
                      },
                      {
                        label:
                          "Run all release checks for the selected workspace and include concurrency diagnostics",
                        description: "",
                      },
                      {
                        label:
                          "Run all release checks for the selected workspace and include accessibility diagnostics",
                        description: "Keep the full option visible before choosing a release gate.",
                      },
                    ],
                  },
                ],
              },
            },
          },
        ],
      },
    ],
  },

  question: {
    runs: [run("waiting")],
    items: [PROMPT, COMMENTARY_RESPONSE],
    pendingInterruptSets: [
      {
        rootRunId: ROOT_RUN_ID,
        sessionId: SESSION_ID,
        createdAt: "2026-07-31T08:00:09.000Z",
        interrupts: [
          {
            type: "question",
            itemId: "item_question",
            runId: ROOT_RUN_ID,
            payload: {
              question: {
                fields: [
                  {
                    type: "choice",
                    header: "Gate",
                    prompt: "Which gate should run next?",
                    options: [
                      {
                        label: "Race detector",
                        description: "Exercise concurrency and cancellation paths.",
                        preview: "go test -race ./...",
                      },
                      {
                        label: "Visual suite",
                        description: "Verify light, dark, long-content, and HITL states.",
                        preview: "npm run test:visual",
                      },
                    ],
                  },
                  {
                    type: "text",
                    header: "Context",
                    prompt: "What should this gate protect?",
                  },
                ],
              },
            },
          },
        ],
      },
    ],
  },
  terminal: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, RESPONSE],
    pendingInterruptSets: [],
  },
  canceled: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: {
          unresolved: [],
          kind: "canceled",
          detail: "Stopped after the requested review.",
        },
      }),
    ],
    items: [
      PROMPT,
      { ...RUNNING_REASONING, id: "item_canceled_reasoning", status: "incomplete" },
      COMMENTARY_RESPONSE,
      CANCELED_QUESTION,
    ],
    pendingInterruptSets: [],
  },
  error: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: {
          unresolved: [],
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
    pendingInterruptSets: [],
  },
  "provider-error": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: {
          unresolved: [],
          kind: "failed",
          problem: { code: "provider_error", recovery: "review", message: "" },
        },
      }),
    ],
    items: [PROMPT],
    pendingInterruptSets: [],
  },
  recovery: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "lost", lossReason: "restart" },
      }),
    ],
    items: [PROMPT],
    pendingInterruptSets: [],
  },
  "cwd-missing": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, RESPONSE],
    pendingInterruptSets: [],
  },
  delegated: {
    runs: [
      run("running"),
      {
        id: "run_child",
        sessionId: SESSION_ID,
        status: "waiting",
        createdAt: "2026-07-31T08:00:03.000Z",
        metrics: { steps: 2, activeDurationMillis: 7_000 },
        provider: RUN_PROVIDER,
        model: RUN_MODEL,
        parentRunId: ROOT_RUN_ID,
        rootRunId: ROOT_RUN_ID,
        spawnedByItemId: "item_delegate",
      },
      ...FANOUT_RUNS,
      {
        id: "run_nested",
        sessionId: SESSION_ID,
        status: "running",
        activeSegmentId: "seg_nested",
        createdAt: "2026-07-31T08:00:05.000Z",
        metrics: { steps: 1, activeDurationMillis: 3_000 },
        provider: RUN_PROVIDER,
        model: RUN_MODEL,
        parentRunId: "run_child",
        rootRunId: ROOT_RUN_ID,
        spawnedByItemId: "item_nested_delegate",
      },
    ],
    items: [
      PROMPT,
      COMMENTARY_RESPONSE,
      {
        type: "toolCall",
        id: "item_delegate",
        runId: ROOT_RUN_ID,
        status: "completed",
        startedAt: "2026-07-31T08:00:02.000Z",
        durationMillis: 940,
        finishedAt: "2026-07-31T08:00:02.940Z",
        safetyClass: "safe",
        tool: {
          name: "delegate_task",
          ...toolPresentationForName("delegate_task"),
          arguments: { summary: "Audit Agent Framework ownership", instructions: "…" },
        },
      },
      message(
        "agentMessage",
        "item_child_response",
        `The framework remains generic. I found no application persistence type in its production graph.\n\n${LONG_RESPONSE_MARKDOWN}`,
        "run_child",
        "commentary",
      ),
      {
        type: "toolCall",
        id: "item_nested_delegate",
        runId: "run_child",
        status: "completed",
        startedAt: "2026-07-31T08:00:04.000Z",
        durationMillis: 610,
        finishedAt: "2026-07-31T08:00:04.610Z",
        safetyClass: "safe",
        tool: {
          name: "delegate_task",
          ...toolPresentationForName("delegate_task"),
          arguments: { summary: "Verify package dependencies", instructions: "…" },
        },
      },
      message(
        "agentMessage",
        "item_nested_response",
        "Package graph verification is still running.",
        "run_nested",
        "commentary",
      ),
      FANOUT_DELEGATE,
      message("agentMessage", "item_fan_ok_answer", LONG_RESPONSE_MARKDOWN, "run_fan_ok"),
      {
        type: "toolCall",
        id: "item_nested_running",
        runId: "run_nested",
        status: "running",
        startedAt: "2026-07-31T08:00:06.000Z",
        safetyClass: "safe",
        tool: {
          name: "grep",
          ...toolPresentationForName("grep"),
          arguments: { pattern: "grid-cols-subgrid", path: "runtime" },
        },
      },
    ],
    pendingInterruptSets: [
      {
        rootRunId: ROOT_RUN_ID,
        sessionId: SESSION_ID,
        createdAt: "2026-07-31T08:00:06.000Z",
        interrupts: [
          {
            type: "approval",
            itemId: "item_child_approval",
            runId: "run_child",
            payload: {
              tool: {
                name: "shell",
                ...toolPresentationForName("shell"),
                arguments: { command: "go list -deps ./..." },
              },
              cause: "workspaceCommand",
              risk: "high",
            },
          },
        ],
      },
    ],
  },
  "long-content": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, LONG_RESPONSE],
    pendingInterruptSets: [],
  },
  "long-conversation": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: LONG_CONVERSATION,
    pendingInterruptSets: [],
  },
  "prose-blocks": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, message("agentMessage", "item_reading_blocks", READING_BLOCKS_MARKDOWN)],
    pendingInterruptSets: [],
  },
  "code-reading": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, message("agentMessage", "item_code_reading", CODE_READING_MARKDOWN)],
    pendingInterruptSets: [],
  },
  "code-history": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      message("agentMessage", "item_code_history_answer", CODE_READING_MARKDOWN),
      message(
        "userMessage",
        "item_code_history_follow_up",
        "Inspect the source behind those observations before changing anything.",
      ),
      message(
        "agentMessage",
        "item_code_history_reply",
        "I inspected the source; every observation is still owned by the Runtime.",
      ),
    ],
    pendingInterruptSets: [],
  },
  "table-reading": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, message("agentMessage", "item_table_reading", TABLE_READING_MARKDOWN)],
    pendingInterruptSets: [],
  },
  "reference-notes": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [
      PROMPT,
      cited(message("agentMessage", "item_notes_1", REFERENCE_NOTES_MARKDOWN), NOTES_CITATIONS),
      cited(
        message(
          "agentMessage",
          "item_notes_2",
          REFERENCE_NOTES_MARKDOWN.replace("A clear answer", "Another answer"),
        ),
        NOTES_CITATIONS.slice(0, 1),
      ),
    ],
    pendingInterruptSets: [],
  },
  callouts: {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, CALLOUT_RESPONSE],
    pendingInterruptSets: [],
  },
  "math-content": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
      }),
    ],
    items: [PROMPT, MATH_RESPONSE],
    pendingInterruptSets: [],
  },
  narrative: {
    runs: [run("waiting")],
    items: [
      NARRATIVE_TURN_1,
      NARRATIVE_REASONING,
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
        { patch: "*** Begin Patch\n*** Add File: useRetryPayment.ts\n…\n*** End Patch" },
        {
          changes: [
            {
              path: "src/checkout/hooks/useRetryPayment.ts",
              status: "added",
              added: 0,
              removed: 0,
            },
          ],
        },
      ),
      NARRATIVE_ANSWER_1,
      NARRATIVE_TURN_2,
      NARRATIVE_ANSWERED_QUESTION,
      NARRATIVE_COMPACTION,
      narrativeTool(
        "item_n_search",
        "web_search",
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
    ],
    pendingInterruptSets: [
      {
        rootRunId: ROOT_RUN_ID,
        sessionId: SESSION_ID,
        createdAt: "2026-07-31T08:02:20.000Z",
        interrupts: [
          {
            type: "approval",
            itemId: "item_n_approval",
            runId: ROOT_RUN_ID,
            payload: {
              tool: {
                name: "shell",
                ...toolPresentationForName("shell"),
                arguments: { command: "rm -rf node_modules .next && pnpm install" },
              },
              cause: "workspaceCommand",
              risk: "high",
            },
          },
        ],
      },
    ],
  },
  "tool-tail": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:05.000Z",
        outcome: { unresolved: [], kind: "completed" },
        metrics: { steps: 5, activeDurationMillis: 5_000 },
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
    pendingInterruptSets: [],
  },

  "tool-skill-pages": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:06.000Z",
        outcome: { unresolved: [], kind: "completed" },
        metrics: { steps: 7, activeDurationMillis: 6_000 },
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
    pendingInterruptSets: [],
  },

  "tool-agentic": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:06.000Z",
        outcome: { unresolved: [], kind: "completed" },
        metrics: { steps: 6, activeDurationMillis: 6_000 },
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
    pendingInterruptSets: [],
  },

  "tool-remote": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:05.000Z",
        outcome: { unresolved: [], kind: "completed" },
        metrics: { steps: 6, activeDurationMillis: 5_000 },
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
    pendingInterruptSets: [],
  },

  "tool-search": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:04.000Z",
        outcome: { unresolved: [], kind: "completed" },
        metrics: { steps: 4, activeDurationMillis: 4_000 },
      }),
    ],
    items: [PROMPT, GLOB_CALL, MEMORY_CALL, TOOL_SEARCH_CALL, RESPONSE],
    pendingInterruptSets: [],
  },

  "tool-shells": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:12.000Z",
        outcome: { unresolved: [], kind: "completed" },
        metrics: { steps: 6, activeDurationMillis: 12_000 },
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
    pendingInterruptSets: [],
  },

  "genui-report": {
    runs: [
      run("finished", {
        finishedAt: "2026-07-31T08:00:01.000Z",
        outcome: { unresolved: [], kind: "completed" },
        metrics: { steps: 3, activeDurationMillis: 1_000 },
      }),
    ],
    items: [
      message(
        "userMessage",
        "item_genui_prompt",
        "Present the plugin delivery review as a report.",
      ),
      {
        ...WAVE_REASONING_ONE,
        text: "Read the package evidence before presenting the delivery review.",
      },
      {
        ...WAVE_READ,
        tool: {
          ...WAVE_READ.tool,
          arguments: { path: "plugins/genui/README.md" },
          result: "Package contents and component activation were verified.",
        },
      },
      {
        type: "toolCall",
        id: "item_genui_report",
        runId: ROOT_RUN_ID,
        status: "completed",
        safetyClass: "safe",
        startedAt: CREATED_AT,
        finishedAt: "2026-07-31T08:00:00.069Z",
        durationMillis: 38,
        tool: {
          name: "genui_present",
          source: installedSource("genui", "present").source,
          arguments: GENUI_REPORT,
          result: GENUI_REPORT,
        },
      },
      message("agentMessage", "item_genui_answer", "The captured delivery review is ready."),
    ],
    pendingInterruptSets: [],
  },

  waves: {
    runs: [run("running")],
    items: [
      PROMPT,
      WAVE_REASONING_ONE,
      WAVE_READ,
      WAVE_GREP,
      WAVE_ANSWER_ONE,
      WAVE_REASONING_TWO,
      WAVE_PATCH,
      WAVE_ANSWER_TWO,
    ],
    pendingInterruptSets: [],
  },
};

export function delegatedApprovalSnapshot(): RuntimeAgentSessionSnapshot {
  const snapshot = structuredClone(RUNTIME_AGENT_SESSION_SNAPSHOTS.delegated);
  snapshot.runs = snapshot.runs.map((value): RunRef => {
    const parked = { ...value };
    delete parked.activeSegmentId;
    if (value.id === ROOT_RUN_ID) return { ...parked, status: "waiting" };
    if (value.id === "run_nested")
      return {
        ...parked,
        status: "finished",
        finishedAt: "2026-07-31T08:00:07.000Z",
        outcome: { unresolved: [], kind: "completed" },
      };
    return value;
  });
  snapshot.items = snapshot.items.map((item) =>
    item.type === "toolCall" && item.id === "item_nested_running"
      ? {
          ...item,
          status: "completed",
          finishedAt: "2026-07-31T08:00:07.000Z",
          durationMillis: 1_000,
          tool: { ...item.tool, result: { hits: [] } },
        }
      : item,
  );
  return snapshot;
}

export function projectRuntimeAgentSnapshot({
  earlierPage,
  ...snapshot
}: RuntimeAgentSessionSnapshot): AgentSessionSnapshot {
  return {
    ...snapshot,
    historyId: `history_${SESSION_ID}`,
    beforeItems: earlierPage?.cursor,
    runs: snapshot.runs.map(runtimeRunFact),
    items: snapshot.items.map(runtimeItem),
  };
}

const RUNTIME_AGENT_SESSION_TAIL_EVENTS: Readonly<Record<VisualAgentState, TailFrame[]>> = {
  empty: [],
  "runtime-down": [],
  "new-session": [],
  idle: [],
  running: [
    tail(1, { type: "item.started", item: RUNNING_REASONING }),
    tail(2, { type: "item.completed", item: RUNNING_SET_PLAN }),
    tail(3, { type: "item.completed", item: RUNNING_READ }),
    tail(4, { type: "item.started", item: RUNNING_TOOL }),
    tail(5, { type: "item.started", item: RUNNING_RESPONSE }),
    tail(6, {
      type: "segment.progress",
      progress: { contextTokens: VISUAL_CONTEXT_TOKENS },
    }),
  ],
  "answer-opening": [
    tail(1, { type: "item.started", item: RUNNING_REASONING }),
    tail(2, { type: "item.completed", item: RUNNING_SET_PLAN }),
    tail(3, { type: "item.completed", item: RUNNING_READ }),
    tail(4, { type: "item.started", item: RUNNING_TOOL }),
    tail(5, { type: "item.started", item: OPENING_RESPONSE }),
    tail(6, {
      type: "segment.progress",
      progress: { contextTokens: VISUAL_CONTEXT_TOKENS },
    }),
  ],
  steer: [
    tail(1, { type: "item.started", item: RUNNING_REASONING }),
    tail(3, { type: "item.completed", item: RUNNING_READ }),
    tail(4, { type: "item.started", item: RUNNING_TOOL }),
    tail(5, { type: "item.started", item: RUNNING_RESPONSE }),
    tail(6, {
      type: "segment.progress",
      progress: { contextTokens: VISUAL_CONTEXT_TOKENS },
    }),
  ],
  waiting: [],
  question: [],
  terminal: [],
  canceled: [],
  error: [],
  "provider-error": [],
  "cwd-missing": [],
  recovery: [],
  delegated: [],
  "long-content": [],
  "long-conversation": [],
  "history-paged": [],
  "prose-blocks": [],
  "code-reading": [],
  "code-history": [],
  "table-reading": [],
  "reference-notes": [],
  "math-content": [],
  callouts: [],
  narrative: [],
  "tool-shells": [],
  "tool-search": [],
  "tool-remote": [],
  "tool-skill-pages": [],
  "genui-report": [],
  "tool-agentic": [],
  "tool-tail": [],
  "question-multi": [],
  waves: [
    tail(1, { type: "item.started", item: WAVE_LIVE_REASONING }),
    tail(2, { type: "item.started", item: WAVE_LIVE_TOOL }),
  ],
};

export const AGENT_SESSION_TAIL_EVENTS: Readonly<Record<VisualAgentState, AgentEventEnvelope[]>> =
  Object.fromEntries(
    Object.entries(RUNTIME_AGENT_SESSION_TAIL_EVENTS).map(([state, frames]) => [
      state,
      frames.map((frame) => tailEvent(frame.index, frame.event)),
    ]),
  ) as Record<VisualAgentState, AgentEventEnvelope[]>;

export const VISUAL_GOALS: Partial<Record<VisualAgentState, GoalReadModel>> = {
  running: {
    sessionId: SESSION_ID,
    incarnationId: "goal-visual-running",
    objective: "Get the desktop suite green on Linux without loosening any gate or skipping a test",
    status: "active",
    used: { runs: 7, costUsd: 4.5, steps: 31 },
    createdAt: "2026-08-12T08:00:00Z",
  },
  terminal: {
    sessionId: SESSION_ID,
    incarnationId: "goal-visual-terminal",
    objective: "Get the desktop suite green on Linux",
    status: "paused",
    used: { runs: 12, costUsd: 5, steps: 58 },
    createdAt: "2026-08-12T08:00:00Z",
  },
  canceled: {
    sessionId: SESSION_ID,
    incarnationId: "goal-visual-canceled",
    objective: "Get the desktop suite green on Linux",
    status: "blocked",
    used: { runs: 4, costUsd: 1.2, steps: 18 },
    createdAt: "2026-08-12T08:00:00Z",
  },
  steer: {
    sessionId: SESSION_ID,
    incarnationId: "goal-visual-steer",
    objective: "Get the desktop suite green on Linux",
    status: "completing",
    used: { runs: 19, costUsd: 4.9, steps: 96 },
    createdAt: "2026-08-12T08:00:00Z",
  },
};

export const VISUAL_SESSION_ID = SESSION_ID;

export const VISUAL_ROOT_RUN_ID = ROOT_RUN_ID;
