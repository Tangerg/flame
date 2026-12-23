import { type TelemetrySnapshot } from "@flame/component-sdk";
import {
  type UsageReport,
  type UsageBucket,
  type PluginInstallation,
  type Role,
  type Source,
  type Release,
} from "@flame/runtime-client/wire";
import { CAPABILITY as MEMORY_CAPABILITY } from "../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as SCHEDULES_CAPABILITY } from "../../../../plugins/schedules/package/io.github.tangerg.flame/contracts/methods.generated";
import { CAPABILITY as USAGE_REPORTS_CAPABILITY } from "../../../../plugins/usagereports/component/methods.generated";
import { VISUAL_PLUGIN_DIGEST, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { type MethodOutputs as MemoryOutputs } from "../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { type MethodOutputs as ScheduleOutputs } from "../../../../plugins/schedules/package/io.github.tangerg.flame/contracts/methods.generated";
import { type MethodOutputs as UsageReportOutputs } from "../../../../plugins/usagereports/component/methods.generated";
import { VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { METHODS as MEMORY_METHODS } from "../../../../plugins/memory/component/methods";
import { METHODS as SCHEDULE_METHODS } from "../../../../plugins/schedules/component/methods";
import { METHODS as USAGE_REPORT_METHODS } from "../../../../plugins/usagereports/contracts/methods";
const visualMemory: MemoryOutputs[typeof MEMORY_METHODS.list]["rows"] = [
  {
    revision: 3,
    id: "mem_00000000000000000000000000000002",
    scope: "project",
    day: "",
    project: "",
    content: "Prefers the diff read worst-risk-first.",
    origin: "auto",
    status: "pending",
    pinned: false,
    sessionId: VISUAL_SESSION_ID,
    createdAt: "2026-07-30T16:20:00Z",
    updatedAt: "2026-07-30T16:20:00Z",
  },
  {
    revision: 7,
    id: "mem_00000000000000000000000000000001",
    scope: "project",
    day: "",
    project: "",
    content: "The compaction cutpoint is chosen by the Runtime, never by the client.",
    origin: "auto",
    status: "active",
    pinned: true,
    sessionId: VISUAL_SESSION_ID,
    createdAt: "2026-07-31T10:00:00Z",
    updatedAt: "2026-07-31T10:00:00Z",
  },
];

export const VISUAL_MEMORY_PAGE: MemoryOutputs[typeof MEMORY_METHODS.list] = {
  rows: visualMemory,
  nextCursor: "",
  capacity: 512,
};

export const VISUAL_USER_MEMORY_PAGE: MemoryOutputs[typeof MEMORY_METHODS.list] = {
  ...VISUAL_MEMORY_PAGE,
  rows: [
    {
      revision: 2,
      id: "mem_00000000000000000000000000000003",
      scope: "user",
      day: "",
      project: "",
      content: "Prefers concise summaries with source paths and concrete next steps.",
      origin: "user",
      status: "active",
      pinned: false,
      sessionId: "",
      createdAt: "2026-07-31T10:00:00Z",
      updatedAt: "2026-07-31T10:00:00Z",
    },
  ],
};

type VisualMemoryRow = MemoryOutputs[typeof MEMORY_METHODS.list]["rows"][number];

const projectMemoryRecord: Pick<VisualMemoryRow, "scope" | "day" | "project"> = {
  scope: "project",
  day: "",
  project: "",
};

export const VISUAL_LONG_MEMORY_PAGE: MemoryOutputs[typeof MEMORY_METHODS.list] = {
  ...VISUAL_MEMORY_PAGE,
  rows: [
    {
      ...projectMemoryRecord,
      revision: 1,
      id: "mem_00000000000000000000000000000010",
      content: [
        "Review findings are reported by risk, then grouped by file.",
        "",
        "Each finding cites the changed line range and the exact command output that supports it; a summary never replaces the recorded evidence.",
      ].join("\n"),
      origin: "auto",
      status: "pending",
      pinned: false,
      sessionId: VISUAL_SESSION_ID,
      createdAt: "2026-07-31T09:12:00Z",
      updatedAt: "2026-07-31T09:12:00Z",
    },
    {
      ...projectMemoryRecord,
      revision: 4,
      id: "mem_00000000000000000000000000000011",
      content: [
        "工作区的格式检查统一使用仓库根目录的配置，不要在子包内另行添加格式化规则。",
        "",
        "",
        "检查失败时先保留原始输出，再说明受影响的文件和行号；不要只给出“已修复”之类的结论。",
      ].join("\n"),
      origin: "auto",
      status: "active",
      pinned: true,
      sessionId: VISUAL_SESSION_ID,
      createdAt: "2026-07-29T15:40:00Z",
      updatedAt: "2026-07-30T08:05:00Z",
    },
    {
      ...projectMemoryRecord,
      revision: 1,
      id: "mem_00000000000000000000000000000012",
      content: [
        "The failing fixture output from the last compaction review is retained at:",
        "",
        `${VISUAL_WORKSPACE_PATH}/.flame/evidence/${"recorded-compaction-boundary-".repeat(6)}trajectory.jsonl`,
        "",
        "Re-read that file before proposing a fix.",
      ].join("\n"),
      origin: "auto",
      status: "pending",
      pinned: false,
      sessionId: VISUAL_SESSION_ID,
      createdAt: "2026-07-31T11:48:00Z",
      updatedAt: "2026-07-31T11:48:00Z",
    },
    {
      ...projectMemoryRecord,
      revision: 3,
      id: "mem_00000000000000000000000000000013",
      content: [
        "Release notes for this workspace are written in English and Chinese.",
        "",
        "Keep both versions in the same entry so reviewers can compare the wording line by line. 中英文版本放在同一条目中，便于逐行对照。",
      ].join("\n"),
      origin: "user",
      status: "active",
      pinned: true,
      sessionId: "",
      createdAt: "2026-07-29T10:00:00Z",
      updatedAt: "2026-07-30T17:25:00Z",
    },
    {
      ...projectMemoryRecord,
      revision: 5,
      id: "mem_00000000000000000000000000000016",
      content:
        "Diff review reads the worktree comparison first and the branch comparison only when the user asks for it. Renamed files are reviewed under their new path, with the previous path kept beside the heading so earlier comments still resolve. Generated resources, lockfiles and snapshots are listed but not reviewed line by line unless their change is unexpected for the task; when that happens the review states which source change should have produced them and whether it is present in the same diff.",
      origin: "auto",
      status: "active",
      pinned: false,
      sessionId: VISUAL_SESSION_ID,
      createdAt: "2026-07-29T16:20:00Z",
      updatedAt: "2026-07-31T09:40:00Z",
    },
    ...VISUAL_MEMORY_PAGE.rows,
  ],
};

const userMemoryRecord: Pick<
  VisualMemoryRow,
  "scope" | "day" | "project" | "origin" | "status" | "sessionId"
> = {
  scope: "user",
  day: "",
  project: "",
  origin: "user",
  status: "active",
  sessionId: "",
};

export const VISUAL_LONG_USER_MEMORY_PAGE: MemoryOutputs[typeof MEMORY_METHODS.list] = {
  ...VISUAL_USER_MEMORY_PAGE,
  rows: [
    {
      ...userMemoryRecord,
      revision: 3,
      id: "mem_00000000000000000000000000000020",
      content: [
        "Answer in the language of the question.",
        "",
        "When a question mixes English and Chinese, reply in Chinese and keep code identifiers, paths and commands in their original form.",
      ].join("\n"),
      pinned: true,
      createdAt: "2026-07-28T09:00:00Z",
      updatedAt: "2026-07-30T11:15:00Z",
    },
    {
      ...userMemoryRecord,
      revision: 1,
      id: "mem_00000000000000000000000000000021",
      content: [
        "回答时先给结论，再列出依据。",
        "",
        "涉及文件时写出完整路径；涉及命令时给出可以直接复制的形式，并说明预期输出。",
      ].join("\n"),
      pinned: false,
      createdAt: "2026-07-29T08:30:00Z",
      updatedAt: "2026-07-29T08:30:00Z",
    },
    {
      ...userMemoryRecord,
      revision: 4,
      id: "mem_00000000000000000000000000000023",
      content:
        "Never report a task as finished while a check is failing or was skipped. State which checks ran, which were not run and why, and paste the relevant failing output verbatim instead of paraphrasing it. If a failure predates the change, say so and show how that was established, for example by running the same check on the unchanged revision.",
      pinned: true,
      createdAt: "2026-07-28T17:45:00Z",
      updatedAt: "2026-07-31T08:20:00Z",
    },
    {
      ...userMemoryRecord,
      revision: 1,
      id: "mem_00000000000000000000000000000024",
      content: [
        "提交说明使用英文，第一行不超过七十二个字符。",
        "",
        "",
        "正文说明改动原因而不是复述差异；如果改动涉及界面，附上前后对比的截图路径。",
      ].join("\n"),
      pinned: false,
      createdAt: "2026-07-30T15:00:00Z",
      updatedAt: "2026-07-30T15:00:00Z",
    },
    ...VISUAL_USER_MEMORY_PAGE.rows,
  ],
};

const VISUAL_SCHEDULE_INSTRUCTION_LINES = [
  "Inspect workspace dependencies.",
  "Run accepted checks.",
  "",
  "Report:",
  "- State concrete risks.",
  "- Preserve exact output.",
  "",
  `/Users/visual/${"retained-evidence-".repeat(8)}request.json`,
] as const;

export const VISUAL_SCHEDULES_PAGE: ScheduleOutputs[typeof SCHEDULE_METHODS.list] = {
  rows: [
    {
      id: "sch_nightly",
      revision: 3,
      title: "Nightly dependency audit",
      instructions: VISUAL_SCHEDULE_INSTRUCTION_LINES.join("\n"),
      cron: "0 2 * * *",
      timeZone: "UTC",
      cwd: "/Users/visual/scope",
      modelSelection: { provider: "openai", model: "gpt-5.6-sol", reasoningEffort: "medium" },
      createdAt: "2026-07-29T08:00:00Z",
      latestRun: {
        sessionId: "ses_visual",
        runId: "run_20260731",
        firedAt: "2026-07-31T02:00:00Z",
      },
      nextRunAt: "2026-08-01T02:00:00Z",
    },
    {
      id: "sch_weekly",
      revision: 3,
      title: "Weekly maintenance notes",
      instructions: "Summarize maintenance work and open questions.",
      cron: "0 9 * * 1",
      timeZone: "UTC",
      cwd: "/Users/visual/scope",
      modelSelection: { provider: "", model: "", reasoningEffort: "" },
      createdAt: "2026-07-28T08:00:00Z",
    },
  ],
  nextCursor: "",
};

export const VISUAL_MEMORY_BINDING: Source = {
  installationId: "11111111-1111-4111-8111-111111111111",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "memory-provider",
  contract: MEMORY_CAPABILITY.reference,
  contractDigest: MEMORY_CAPABILITY.contract,
};

export const VISUAL_SCHEDULES_BINDING: Source = {
  installationId: "22222222-2222-4222-8222-222222222222",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "schedules-provider",
  contract: SCHEDULES_CAPABILITY.reference,
  contractDigest: SCHEDULES_CAPABILITY.contract,
};

export const VISUAL_USAGE_REPORTS_BINDING: Source = {
  installationId: "44444444-4444-4444-8444-444444444444",
  release: VISUAL_PLUGIN_DIGEST,
  contributionId: "usage-reports",
  contract: USAGE_REPORTS_CAPABILITY.reference,
  contractDigest: USAGE_REPORTS_CAPABILITY.contract,
};

function usageBucket(
  calls: number,
  input: string | undefined,
  output: string | undefined,
  price: string | undefined,
  missing = 0,
  unpriced = 0,
): UsageBucket {
  return {
    callCount: calls,
    tokens: {
      ...(input !== undefined ? { input } : {}),
      ...(output !== undefined ? { output } : {}),
      completeness: missing === calls ? "unknown" : missing > 0 ? "partial" : "complete",
    },
    estimated: price === undefined ? [] : [{ currency: "USD", amount: price }],
    cost: [],
    coverage: {
      possible: calls,
      reported: calls - missing,
      missing,
      estimated: calls - unpriced,
      unpriced,
      priced: 0,
      settled: calls - missing,
      failed: 0,
      unknown: missing,
    },
  };
}
export const VISUAL_USAGE: UsageReport = {
  observedAt: "2026-10-20T00:00:00Z",
  until: "2026-10-20T00:00:00Z",
  zone: "UTC",
  sessions: 7,
  runs: 24,
  totals: usageBucket(24, "128400", "41900", "4.12"),
  items: [
    {
      provider: "openai",
      model: "gpt-5.6-sol",
      day: "2026-10-18",
      origin: "human",
      ...usageBucket(18, "96300", "31200", "3.04"),
    },
    {
      provider: "anthropic",
      model: "claude-opus-5",
      day: "2026-10-19",
      origin: "automatic",
      ...usageBucket(6, "32100", "10700", "1.08"),
    },
  ],
};
function savedUsage(id: string, since: string, observedAt: string, totals: UsageBucket) {
  return {
    id: id.repeat(64),
    period: "daily" as const,
    observedAt,
    since,
    summary: {
      observedAt,
      until: observedAt,
      from: since,
      zone: "UTC",
      totals,
      items: [{ day: since.slice(0, 10), ...totals }],
      sessions: 1,
      runs: totals.callCount,
    },
  };
}
export const VISUAL_USAGE_REPORTS: readonly UsageReportOutputs[typeof USAGE_REPORT_METHODS.get][] =
  [
    {
      id: "b".repeat(64),
      period: "weekly",
      observedAt: VISUAL_USAGE.observedAt,
      since: "2026-10-13T00:00:00Z",
      summary: { ...VISUAL_USAGE, from: "2026-10-13T00:00:00Z" },
    },
    savedUsage(
      "a",
      "2026-10-19T08:00:00Z",
      "2026-10-20T08:00:00Z",
      usageBucket(6, "9007199254740993", "0", "0", 0, 1),
    ),
    savedUsage(
      "c",
      "2026-10-18T08:00:00Z",
      "2026-10-19T08:00:00Z",
      usageBucket(3, "420", "18", "0.025", 1, 2),
    ),
    savedUsage(
      "d",
      "2026-10-17T08:00:00Z",
      "2026-10-18T08:00:00Z",
      usageBucket(1, undefined, undefined, undefined, 1, 1),
    ),
  ];

const VISUAL_TRACE_ID = "0123456789abcdef0123456789abcdef";

const VISUAL_SPAN_ATTRS = {
  source: "workspace.preview",
  path: "/Users/visual/scope/apps/web/src/features/workspace/ui/files/FileWorkspace.tsx",
};

export const VISUAL_DIAGNOSTICS: TelemetrySnapshot = {
  spans: [
    {
      id: "0000000000000001",
      traceId: VISUAL_TRACE_ID,
      name: "workspace.preview.read",
      kind: "internal",
      startMs: 1_785_484_800_000,
      durationMillis: 3,
      status: "unset",
      attrs: VISUAL_SPAN_ATTRS,
    },
    {
      id: "0000000000000002",
      traceId: VISUAL_TRACE_ID,
      parentSpanId: "0000000000000001",
      name: "workspace.preview.decode",
      kind: "internal",
      startMs: 1_785_484_801_000,
      durationMillis: 21.5,
      status: "ok",
      attrs: VISUAL_SPAN_ATTRS,
    },
    {
      id: "0000000000000003",
      traceId: VISUAL_TRACE_ID,
      parentSpanId: "0000000000000001",
      name: "workspace.preview.refresh",
      kind: "internal",
      startMs: 1_785_484_802_000,
      durationMillis: 42,
      status: "error",
      statusMessage: "The source changed after the accepted preview request.",
      attrs: VISUAL_SPAN_ATTRS,
    },
  ],
  metrics: [
    {
      id: "workspace.preview.latency",
      name: "workspace.preview.latency",
      description: "Preview decoding duration",
      kind: "histogram",
      unit: "ms",
      attrs: { source: "workspace.preview" },
      count: 12,
      sum: 840,
      p50: 50,
      p95: 100,
      avg: 70,
    },
    {
      id: "workspace.preview.opens",
      name: "workspace.preview.opens",
      description: "Accepted preview opens",
      kind: "counter",
      unit: "{preview}",
      attrs: { source: "workspace.preview" },
      count: 24,
      sum: 24,
    },
  ],
  logs: [
    {
      id: "provider-notice",
      timeMs: 1_785_484_802_000,
      severity: "PROVIDER_NOTICE",
      body: "\n  Provider notice: cache warmed.\n\n    detail: 3 entries\n",
      attrs: { source: "workspace.preview" },
    },
    {
      id: "reading-log",
      timeMs: 1_785_484_803_000,
      severity: "ERROR",
      body: [
        "",
        "Workspace preview could not be refreshed.",
        "",
        "Error: the file changed after the accepted request.",
        "    at refresh (/Users/visual/scope/apps/web/src/features/workspace/ui/files/FileWorkspace.tsx:89:7)",
        "The last accepted preview remains available.",
      ].join("\n"),
      traceId: VISUAL_TRACE_ID,
      spanId: "0000000000000003",
      attrs: { source: "workspace.preview" },
    },
  ],
};

export function visualPackage(
  id: string,
  name: string,
  digest: string,
  declarations: Partial<Pick<Release, "servers" | "contributions" | "components" | "points">>,
) {
  const selected = { digest, name, packageVersion: "2.0.0", isolated: false, description: "" };
  const installation: PluginInstallation = {
    management: "manual",
    id,
    source: { kind: "catalog", catalogId: "visual", entryId: name, sha256: digest },
    enabled: true,
    inputs: {},
    disabledServers: [],
    disabledSkills: [],
    realization: "available",
    presentation: "admitted",
    unavailableBackends: [],
    version: "1",
    selected,
  };
  const release: Release = {
    installationId: id,
    release: digest,
    summary: selected,
    contributions: [],
    values: [],
    points: [],
    terminalViews: [],
    components: [],
    servers: [],
    inputs: [],
    skills: [],
    locales: [],
    themes: [],
    diagnostics: [],
    assets: [],
    ...declarations,
  };
  return { installation, release };
}

const sources = [
  [VISUAL_MEMORY_BINDING, "memory", MEMORY_CAPABILITY],
  [VISUAL_SCHEDULES_BINDING, "schedules", SCHEDULES_CAPABILITY],
  [VISUAL_USAGE_REPORTS_BINDING, "usagereports", USAGE_REPORTS_CAPABILITY],
] as const;

export const VISUAL_PACKAGES = sources.map(([source, server, contract]) =>
  visualPackage(source.installationId, `flame.${server}`, source.release, {
    contributions: [
      {
        id: source.contributionId,
        source,
        serverId: server,
        operations: [],
        composition: contract.composition,
        scope: contract.scope,
        roles: contract.composition === "selection" ? [contract.reference] : [],
        requirements: [],
        afterRun: false,
        background: false,
      },
    ],
    servers: [
      {
        id: server,
        args: [],
        onDemand: false,
        ...(server === "usagereports"
          ? { runtime: "node", entry: "backend/start.mjs" }
          : { runtime: "native", entry: `bin/${server}` }),
      },
    ],
  }),
);

export const VISUAL_PLUGIN_PROVIDERS: Role[] = VISUAL_PACKAGES.flatMap(({ release }) =>
  release.contributions.flatMap(({ source, roles }) =>
    roles.map((role) => ({
      role,
      version: "1",
      availability: "available",
      choice: {
        installationId: source.installationId,
        contributionId: source.contributionId,
        contractDigest: source.contractDigest,
      },
      resolved: source,
      candidates: [source],
    })),
  ),
);
