import type { LogRow, MetricRow, SpanRow, TelemetrySnapshot } from "@flame/component-sdk";

const OPENED = Date.UTC(2026, 6, 31, 8, 0, 0);

interface Call {
  method: string;
  ms: number;
  /** Seconds after the client opened. */
  at: number;
  failure?: { status?: number; message: string };
}

const CALLS: readonly Call[] = [
  { method: "host.acquire", at: 0.012, ms: 38.21 },
  { method: "host.openRealm", at: 0.054, ms: 12.4 },
  { method: "plugins.list", at: 0.071, ms: 41.87 },
  { method: "plugins.locale", at: 0.116, ms: 9.02 },
  { method: "sessions.list", at: 0.117, ms: 64.9 },
  { method: "providers.list", at: 0.118, ms: 22.73 },
  { method: "models.list", at: 0.121, ms: 187.36 },
  { method: "models.role", at: 0.122, ms: 7.4 },
  { method: "sessions.snapshot", at: 0.21, ms: 96.14 },
  { method: "sessions.watch", at: 0.309, ms: 18.66 },
  { method: "goals.get", at: 0.311, ms: 5.18 },
  { method: "plans.get", at: 0.312, ms: 6.93 },
  { method: "plugins.asset", at: 0.34, ms: 27.5 },
  { method: "plugins.asset", at: 0.341, ms: 31.09 },
  { method: "sessions.update", at: 41.6, ms: 14.27 },
  { method: "plugins.stream", at: 98.4, ms: 21.95 },
  { method: "usage.report", at: 98.9, ms: 412.6 },
  { method: "usage.report", at: 98.901, ms: 655.02 },
  { method: "skills.library", at: 143.2, ms: 58.31 },
  {
    method: "skills.discover",
    at: 143.3,
    ms: 30_004.7,
    failure: { message: "The catalog did not answer within 30 seconds." },
  },
  { method: "runs.steer", at: 176.8, ms: 11.84 },
  { method: "runs.respond", at: 181.4, ms: 16.02 },
  {
    method: "plugins.call",
    at: 214.9,
    ms: 73.45,
    failure: { status: 409, message: "The file changed after the accepted request." },
  },
  { method: "plugins.call", at: 215.8, ms: 69.13 },
  { method: "sessions.get", at: 260.2, ms: 8.77 },
  { method: "runs.list", at: 260.3, ms: 19.58 },
  { method: "sessions.create", at: 302.5, ms: 24.6 },
  { method: "runs.cancel", at: 355.1, ms: 12.31 },
  { method: "sessions.snapshot", at: 402.7, ms: 118.4 },
  { method: "sessions.watch", at: 402.9, ms: 17.2 },
];

const RUNS = [
  { at: 42.3, ms: 211.8, call: { method: "runs.start", at: 42.301, ms: 83.92 } },
  { at: 303.1, ms: 164.5, call: { method: "runs.start", at: 303.102, ms: 71.06 } },
  {
    at: 354.6,
    ms: 1_482,
    call: { method: "goals.start", at: 354.604, ms: 1_460.3 },
  },
] as const;

function* spans(): Generator<SpanRow> {
  let issued = 0;
  const hex = (length: number) => {
    // A fixed sequence that looks like the random IDs the client issues.
    let digits = "";
    let state = ++issued;
    while (digits.length < length) {
      state = (state * 48271 + 11) % 2147483647;
      digits += (state >>> 7).toString(16);
    }
    return digits.slice(0, length);
  };
  const rpc = ({ method, at, ms, failure }: Call, trace = hex(32), parent?: string): SpanRow => {
    const status = failure ? failure.status : 200;
    return {
      id: hex(16),
      traceId: trace,
      parentSpanId: parent,
      name: `rpc ${method}`,
      kind: "client",
      startMs: OPENED + at * 1000,
      durationMillis: ms,
      status: failure ? "error" : "ok",
      statusMessage: failure?.message,
      attrs: {
        "rpc.system": "jsonrpc",
        "rpc.method": method,
        ...(status && {
          "rpc.http.status_code": status,
          "flame.request_id": `req_${hex(20)}`,
        }),
      },
    };
  };
  for (const call of CALLS) yield rpc(call);
  for (const { at, ms, call } of RUNS) {
    const trace = hex(32);
    const id = hex(16);
    yield rpc(call, trace, id);
    yield {
      id,
      traceId: trace,
      name: "agent.run",
      kind: "internal",
      startMs: OPENED + at * 1000,
      durationMillis: ms,
      status: "ok",
      attrs: {
        "flame.session_id": "0196f2c4-5a1e-7b30-9c44-2f6d8e01b7a3",
        "flame.run_id": `run_${hex(20)}`,
      },
    };
  }
}

const EVENTS = [
  ["change", 1_284],
  ["preview", 18_406],
  ["previewEnd", 212],
  ["reset", 1],
] as const;

const METRICS: readonly MetricRow[] = [
  ...EVENTS.map(([eventType, count]): MetricRow => ({
    id: `flame.session.event.count:${eventType}`,
    name: "flame.session.event.count",
    description: "Session notifications delivered to active views",
    kind: "counter",
    unit: "",
    attrs: { eventType },
    count,
    sum: count,
  })),
  {
    id: "flame.session.projection.duration",
    name: "flame.session.projection.duration",
    description: "Time spent projecting a committed Session snapshot",
    kind: "histogram",
    unit: "ms",
    attrs: {},
    count: 1_497,
    sum: 2_163.4,
    p50: 5,
    p95: 10,
    avg: 1.445,
  },
  {
    id: "flame.mermaid.render.duration",
    name: "flame.mermaid.render.duration",
    description: "Time spent rendering one mermaid diagram",
    kind: "histogram",
    unit: "ms",
    attrs: {},
    count: 7,
    sum: 1_906.2,
    p50: 250,
    p95: 750,
    avg: 272.3,
  },
];

const LOGS: readonly [at: number, severity: string, plugin: string, body: string][] = [
  [0.03, "INFO", "flame.builtin.observability", "Local telemetry is ready."],
  [0.13, "DEBUG", "flame.builtin.i18n", "Using the bundled English catalog."],
  [
    0.31,
    "WARN",
    "flame.builtin.provider-catalog",
    "The model catalog is 26 hours old. Showing the saved copy.",
  ],
  [
    98.6,
    "ERROR",
    "flame.builtin.plugins-pane",
    [
      "Component module could not be loaded.",
      "",
      "TypeError: Failed to fetch dynamically imported module",
      "    at loadComponent (packages/components/load.ts:89:7)",
      "    at async mountComponent (packages/components/mount.tsx:141:22)",
    ].join("\n"),
  ],
  [99.4, "INFO", "flame.builtin.plugins-pane", "Component module loaded on the second attempt."],
  [
    173.3,
    "WARN",
    "flame.builtin.plugins-pane",
    "skills.discover took longer than its budget of 30 seconds, so the page shows what it already had.",
  ],
  [
    215,
    "ERROR",
    "flame.builtin.approvals-pane",
    "The preview is out of date: the file changed after the accepted request.",
  ],
  [402.8, "INFO", "flame.builtin.projects", '{"reason":"reconnected","attempt":2,"waitedMs":750}'],
];

/** A session's telemetry in the order the client recorded it: oldest first, spans as they ended. */
export function visualTelemetry(): TelemetrySnapshot {
  const recorded = [...spans()].sort(
    (a, b) => a.startMs + a.durationMillis - (b.startMs + b.durationMillis),
  );
  const conflict = recorded.find(({ attrs }) => attrs["rpc.http.status_code"] === 409);
  return {
    spans: recorded,
    metrics: [...METRICS],
    logs: LOGS.map(([at, severity, plugin, body], index): LogRow => ({
      id: `log-${index + 1}`,
      timeMs: OPENED + at * 1000,
      severity,
      body,
      traceId: at === 215 ? conflict?.traceId : undefined,
      spanId: at === 215 ? conflict?.id : undefined,
      attrs: { "scope.name": plugin },
    })),
  };
}
