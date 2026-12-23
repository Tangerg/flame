import type {
  TokenUsage,
  UsageBucket,
  UsageReport,
  UsageReportRequest,
} from "@flame/runtime-client/wire";

const DAY = 86_400_000;
const MODELS = [
  { provider: "anthropic", model: "claude-opus-5-6", input: 5, output: 25, share: 0.5 },
  { provider: "openai", model: "gpt-5.6-sol", input: 2, output: 14, share: 0.3 },
  { provider: "anthropic", model: "claude-haiku-5-5", input: 0.8, output: 4, share: 0.17 },
  // No catalog price, so its attempts add tokens and no estimate.
  { provider: "ollama", model: "qwen4-coder:32b", share: 0.03 },
] as const;
const ORIGINS = ["human", "human", "automatic", "model"] as const;

interface Attempt {
  at: number;
  provider: string;
  model: string;
  origin: string;
  sessionId: string;
  tokens?: { input: number; output: number; cacheRead: number };
  usd?: number;
}

function* attempts(now: number, sessions: readonly string[]): Generator<Attempt> {
  // A fixed sequence, so two captures of one day look the same.
  let state = 20;
  const random = () => (state = (state * 48271) % 2147483647) / 2147483647;
  for (let day = 47; day >= 0; day--) {
    const date = new Date(now - day * DAY);
    const weekend = date.getDay() % 6 === 0;
    const quiet = day > 28 && day < 34;
    const count = quiet ? 0 : Math.round((weekend ? 4 : 26) * (0.4 + random()));
    for (let i = 0; i < count; i++) {
      let pick = random();
      const model = MODELS.find(({ share }) => (pick -= share) < 0) ?? MODELS[0];
      const input = Math.round(4000 + random() * 90_000);
      const output = Math.round(200 + random() * 6000);
      const answered = random() > 0.02;
      yield {
        at: date.getTime() - random() * (day ? DAY / 2 : DAY / 24),
        provider: model.provider,
        model: model.model,
        origin: ORIGINS[Math.floor(random() * ORIGINS.length)]!,
        sessionId: sessions[Math.floor(random() ** 2 * sessions.length)] ?? "visual-session",
        tokens: answered ? { input, output, cacheRead: Math.round(input * 0.7) } : undefined,
        usd:
          answered && "input" in model
            ? (input * model.input + output * model.output) / 1e6
            : undefined,
      };
    }
  }
}

function total(calls: readonly Attempt[]): UsageBucket {
  const reported = calls.filter(({ tokens }) => tokens);
  const priced = calls.filter(({ usd }) => usd !== undefined);
  const sum = (field: "input" | "output" | "cacheRead") =>
    String(reported.reduce((value, { tokens }) => value + tokens![field], 0));
  const missing = calls.length - reported.length;
  return {
    callCount: calls.length,
    tokens: {
      ...(reported.length && {
        input: sum("input"),
        output: sum("output"),
        cacheRead: sum("cacheRead"),
      }),
      completeness: missing ? (reported.length ? "partial" : "unknown") : "complete",
    } satisfies TokenUsage,
    cost: [],
    estimated: priced.length
      ? [
          {
            currency: "USD",
            amount: priced.reduce((value, { usd }) => value + usd!, 0).toFixed(6),
          },
        ]
      : [],
    coverage: {
      possible: calls.length,
      reported: reported.length,
      missing,
      estimated: priced.length,
      priced: 0,
      unpriced: calls.length - priced.length,
      settled: reported.length,
      failed: missing,
      unknown: 0,
    },
  };
}

/** Seven weeks of recorded attempts, counted for any period, zone and grouping. */
export function visualUsage(
  { from, until, zone = "UTC", groupBy = [] }: UsageReportRequest,
  sessions: readonly string[],
): UsageReport {
  const now = Date.now();
  const end = until ? Date.parse(until) : now;
  const day = new Intl.DateTimeFormat("sv", { timeZone: zone, dateStyle: "short" });
  const calls = [...attempts(now, sessions)].filter(
    ({ at }) => at < end && (!from || at >= Date.parse(from)),
  );
  const groups = new Map<string, Attempt[]>();
  const keys = new Map<string, Partial<UsageBucket>>();
  for (const call of calls) {
    const key: Partial<UsageBucket> = {
      ...(groupBy.includes("day") && { day: day.format(call.at) }),
      ...(groupBy.includes("provider") && { provider: call.provider }),
      ...(groupBy.includes("model") && { model: call.model }),
      ...(groupBy.includes("origin") && { origin: call.origin }),
      ...(groupBy.includes("session") && { sessionId: call.sessionId }),
    };
    const id = JSON.stringify(key);
    keys.set(id, key);
    groups.set(id, [...(groups.get(id) ?? []), call]);
  }
  return {
    observedAt: new Date(now).toISOString(),
    until: new Date(end).toISOString(),
    zone,
    ...(from && { from }),
    totals: total(calls),
    items: [...groups]
      .map(([id, group]) => ({ ...keys.get(id), ...total(group) }))
      .toSorted((a, b) => (a.day ?? "").localeCompare(b.day ?? "")),
    sessions: new Set(calls.map(({ sessionId }) => sessionId)).size,
    runs: Math.ceil(calls.length / 6),
  };
}
