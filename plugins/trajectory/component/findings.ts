import { problemText, type Translate } from "@flame/component-sdk";
import type {
  FailureData,
  ModelCall,
  Outcome,
  TokenUsage,
  UsageSummary,
} from "@flame/runtime-client/wire";
import type { Fact } from "@flame/ui";
import type { ObservationRow } from "./evidence";
import type { Formatters } from "./format";
import {
  duration,
  readable,
  resolution,
  type RecordEntry,
} from "./recordFacts";

function explain(problem: FailureData, t: Translate) {
  const text = problemText(problem, t);
  return problem.message === text ? [text] : [text, problem.message];
}

function outcomeProblems(outcome: Outcome | undefined, t: Translate) {
  switch (outcome?.kind) {
    case "failed":
      return explain(outcome.problem, t);
    case "canceled":
      return [outcome.detail];
    case "lost":
      return [t(`common.loss.${outcome.lossReason}`), outcome.detail];
    default:
      return [];
  }
}

function rowProblems(row: ObservationRow, t: Translate) {
  switch (row.kind) {
    case "run":
      return outcomeProblems(row.run.outcome, t);
    case "item": {
      const { body } = row.item;
      return [
        ...(body.type === "tool" && body.problem
          ? explain(body.problem, t)
          : []),
        resolution(row)?.reason,
      ];
    }
    case "modelCall":
      return [row.call.failure];
    default:
      return [];
  }
}

/** Why the record needs a look. */
export const problems = (row: ObservationRow, t: Translate) =>
  rowProblems(row, t).filter((message) => message !== undefined);

const TOKENS = [
  ["input", "fact.inputTokens"],
  ["cacheRead", "fact.cacheReadTokens"],
  ["cacheWrite", "fact.cacheWriteTokens"],
  ["output", "fact.outputTokens"],
  ["reasoning", "fact.reasoningTokens"],
] as const satisfies readonly (readonly [keyof TokenUsage, string])[];

function spending(
  { tokens, cost }: Pick<UsageSummary, "tokens" | "cost">,
  t: Translate,
  fmt: Formatters,
): Fact[] {
  if (!tokens) return [[t("fact.usage"), t("value.unrecorded")]];
  const facts: Fact[] = [];
  for (const [field, key] of TOKENS) {
    if (tokens[field] !== undefined) {
      facts.push([t(key), fmt.count(tokens[field])]);
    }
  }
  facts.push([t("fact.cost"), cost ? fmt.cost(cost) : t("value.unpriced")]);
  return facts;
}

function runFacts(
  row: Extract<ObservationRow, { kind: "run" }>,
  t: Translate,
  fmt: Formatters,
) {
  const facts: Fact[] = [];
  const { usage, activeMs } = row.run;
  const active = Number(activeMs);
  const waited = (duration(row) ?? 0) - active >= 1_000;
  if (active && waited) facts.push([t("fact.active"), fmt.duration(active)]);
  const { calls, reported } = usage;
  if (reported > 0 && reported < calls) {
    facts.push([t("fact.usage"), t("value.partial")]);
  }
  if (calls > 0) facts.push(...spending(usage, t, fmt));
  return facts;
}

function callFacts(call: ModelCall, t: Translate, fmt: Formatters) {
  const facts: Fact[] = [];
  if (call.served && call.served !== call.requested.model) {
    facts.push([t("fact.servedModel"), call.served]);
  }
  if (call.firstOutputMs !== undefined) {
    facts.push([t("fact.firstOutput"), fmt.duration(call.firstOutputMs)]);
  }
  if (call.state !== "started") facts.push(...spending(call, t, fmt));
  if (call.state === "unknown" && call.endedAt) {
    facts.push([t("fact.settlement"), fmt.moment(call.endedAt)]);
  }
  return facts;
}

function toolFacts(
  { row, attempts }: RecordEntry,
  t: Translate,
  fmt: Formatters,
) {
  const { approval } = readable(row, t);
  const facts: Fact[] = [];
  if (approval) {
    facts.push([
      t("fact.approval"),
      `${approval.label} · ${fmt.clock(approval.at)}`,
    ]);
  }
  if (attempts.length > 1) {
    for (const attempt of attempts) {
      facts.push([
        fmt.clock(attempt.trace.occurredAt),
        `${t("title.toolAttempt")} · ${readable(attempt, t).state}`,
      ]);
    }
  }
  return facts;
}

export function recordedFacts(
  entry: RecordEntry,
  t: Translate,
  fmt: Formatters,
) {
  const { row } = entry;
  const facts: Fact[] = [];
  if (!row.trace.runId) facts.push([t("title.run"), t("value.sessionOnly")]);
  switch (row.kind) {
    case "run":
      return [...facts, ...runFacts(row, t, fmt)];
    case "modelCall":
      return [...facts, ...callFacts(row.call, t, fmt)];
    case "item":
      return [...facts, ...toolFacts(entry, t, fmt)];
    default:
      return facts;
  }
}

/** Nobody saw how the provider ended it, so an unrecorded usage says nothing. */
export const unobserved = (row: ObservationRow) =>
  row.kind === "modelCall" && row.call.state === "unknown";
