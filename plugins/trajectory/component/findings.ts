import { problemText, type Translate } from "@flame/component-sdk";
import type { ItemBody, Outcome, TokenUsage } from "@flame/runtime-client/wire";
import type { Fact } from "@flame/ui";
import type { ObservationRow } from "./evidence";
import type { Formatters } from "./format";
import { blockText, modelName } from "./recordedText";
import { duration, readable, type RecordEntry } from "./recordFacts";

function outcomeProblems(outcome: Outcome | undefined, t: Translate) {
  switch (outcome?.kind) {
    case "failed":
    case "timedOut": {
      const { code, message } = outcome.problem;
      const text = problemText(outcome.problem, t);
      return message === code || message === text ? [text] : [text, message];
    }
    case "canceled":
      return [outcome.detail];
    case "lost":
      return [t(`loss.${outcome.lossReason}`), outcome.detail];
    default:
      return [];
  }
}

function toolProblem(body: ItemBody) {
  if (body.type !== "tool" || !body.problem) return;
  const { code, message } = body.problem;
  // A refused call usually returns the same words as its output.
  const repeated = body.result?.some((block) =>
    blockText(block).includes(message),
  );
  return repeated || message === code ? undefined : message;
}

function rowProblems(row: ObservationRow, t: Translate) {
  switch (row.kind) {
    case "run":
      return outcomeProblems(row.run.outcome, t);
    case "invocation":
      return [row.call.problem?.message];
    case "item":
      return [toolProblem(row.item.body)];
    // A provider request only repeats that it failed. Its Run says why.
    default:
      return [];
  }
}

/** Why the record needs a look. */
export const problems = (row: ObservationRow, t: Translate) =>
  [
    ...rowProblems(row, t),
    ...row.trace.effects.map((effect) => effect.problem?.message),
  ].filter((message) => message !== undefined);

const TOKENS = [
  ["input", "fact.inputTokens"],
  ["cacheRead", "fact.cacheReadTokens"],
  ["cacheWrite", "fact.cacheWriteTokens"],
  ["output", "fact.outputTokens"],
  ["reasoning", "fact.reasoningTokens"],
] as const satisfies readonly (readonly [keyof TokenUsage, string])[];

function usageFacts(usage: TokenUsage, t: Translate, fmt: Formatters) {
  const facts: Fact[] = [];
  if (usage.completeness === "partial")
    facts.push([t("fact.usage"), t("value.partial")]);
  for (const [field, key] of TOKENS)
    if (usage[field] !== undefined)
      facts.push([t(key), fmt.count(usage[field])]);
  if (usage.cost) facts.push([t("fact.cost"), fmt.cost(usage.cost)]);
  return facts;
}

function callFacts(
  { row, attempts }: RecordEntry,
  t: Translate,
  fmt: Formatters,
) {
  const call = row.kind === "invocation" ? row.call : undefined;
  const attempt = [row, ...attempts].find(
    (record) => record.kind === "attempt",
  )?.attempt;
  const source = call ?? attempt;
  if (!source) return [];
  const facts: Fact[] = [];
  if (call && attempt && attempt.actual.model !== call.requested.model)
    facts.push([t("fact.servedModel"), modelName(attempt.actual)]);
  if (source.firstOutputMs !== undefined)
    facts.push([t("fact.firstOutput"), fmt.duration(source.firstOutputMs)]);
  const usage = attempt?.usage ?? source.usage;
  if (usage) facts.push(...usageFacts(usage, t, fmt));
  else facts.push([t("fact.usage"), t("value.unrecorded")]);
  // Only the provider request knows the price.
  if (attempt?.usage && !attempt.usage.cost)
    facts.push([t("fact.cost"), t("value.unpriced")]);
  if (source.state === "unknown" && source.endedAt)
    facts.push([t("fact.settlement"), fmt.moment(source.endedAt)]);
  return facts;
}

function toolFacts(
  { row, attempts }: RecordEntry,
  t: Translate,
  fmt: Formatters,
) {
  const { approval } = readable(row, t);
  const facts: Fact[] = [];
  if (approval)
    facts.push([
      t("fact.approval"),
      `${approval.label} · ${fmt.clock(approval.at)}`,
    ]);
  if (attempts.length > 1)
    for (const attempt of attempts)
      facts.push([
        fmt.clock(attempt.trace.occurredAt),
        `${t("title.toolAttempt")} · ${readable(attempt, t).state}`,
      ]);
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
    case "run": {
      const active = Number(row.activeMs);
      const waited = (duration(row) ?? 0) - active >= 1_000;
      if (active && waited)
        facts.push([t("fact.active"), fmt.duration(active)]);
      return [...facts, ...usageFacts(row.usage, t, fmt)];
    }
    case "invocation":
    case "attempt":
      return [...facts, ...callFacts(entry, t, fmt)];
    case "item":
      return [...facts, ...toolFacts(entry, t, fmt)];
    default:
      return facts;
  }
}

/** Nobody saw how the provider ended it, so an unrecorded usage says nothing. */
export const unobserved = (row: ObservationRow) =>
  (row.kind === "invocation" && row.call.state === "unknown") ||
  (row.kind === "attempt" && row.attempt.state === "unknown");
