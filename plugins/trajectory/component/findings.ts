import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import type { Fact } from "@flame/ui";
import { readable } from "./recordFacts";
import type { ObservationRow } from "./evidence";

export function observationFindings(
  row: ObservationRow,
  t: Translate,
  moment: (iso: string) => ReactNode,
) {
  const { trace } = row;
  const facts: Fact[] = [
    [t("fact.recordId"), trace.id],
    [t("fact.runId"), trace.runId ?? t("value.sessionOnly")],
  ];
  const notes: ReactNode[] = [];
  if (row.kind === "run") {
    const run = row.run;
    if (run.rootRunId !== run.id)
      facts.push([t("fact.rootRunId"), run.rootRunId]);
    if (run.parentRunId) facts.push([t("fact.parentRunId"), run.parentRunId]);
    if (run.spawnedByItemId)
      facts.push([t("fact.delegatingItemId"), run.spawnedByItemId]);
  }
  if (row.kind === "item") {
    const { approval } = readable(row, t);
    if (approval) facts.push([t("fact.approval"), approval]);
  }
  if (row.kind === "invocation" || row.kind === "attempt") {
    const source = row.kind === "invocation" ? row.call : row.attempt;
    const missing = t("value.unrecorded");
    facts.push([
      t("fact.settlement"),
      source.endedAt ? moment(source.endedAt) : missing,
    ]);
    if (source.endedAt && source.state !== "unknown") {
      const ms = Date.parse(source.endedAt) - Date.parse(source.startedAt);
      if (ms >= 0) facts.push([t("fact.wallDurationMs"), ms]);
    }
    facts.push(
      [t("fact.firstOutputMs"), source.firstOutputMs ?? missing],
      [t("fact.inputTokens"), source.usage?.input ?? missing],
      [t("fact.outputTokens"), source.usage?.output ?? missing],
    );
    for (const [field, key] of [
      ["cacheRead", "fact.cacheReadTokens"],
      ["cacheWrite", "fact.cacheWriteTokens"],
      ["reasoning", "fact.reasoningTokens"],
    ] as const) {
      const tokens = source.usage?.[field];
      if (tokens !== undefined) facts.push([t(key), tokens]);
    }
    if (row.kind === "invocation") {
      facts.push([t("fact.origin"), row.call.origin]);
    } else {
      const { cost } = row.attempt.usage ?? {};
      facts.push(
        [t("fact.callingOperation"), row.attempt.callId],
        [t("fact.origin"), row.attempt.caller.id],
        [
          t("fact.cost"),
          cost ? `${cost.amount} ${cost.currency}` : t("value.unpriced"),
        ],
      );
    }
    if (source.state === "unknown")
      notes.push(
        t(
          row.kind === "invocation"
            ? "note.outcomeUnobserved"
            : "note.providerUnobserved",
        ),
      );
    if (source.problem) notes.push(source.problem.message);
  }
  return { facts, notes };
}
