import type { Translate } from "@flame/component-sdk";
import {
  Activity,
  Archive,
  Bot,
  CircleInfo,
  Cpu,
  ListChecks,
  MessageQuestion,
  Server,
  Sparkles,
  User,
  Wrench,
} from "@flame/icons/react";
import type { ItemKind, TokenUsage } from "@flame/runtime-client/wire";
import {
  RecordExcerpt,
  RecordMeta,
  RecordSummary,
  type IconGlyph,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { ObservationRow } from "./evidence";
import type { Formatters } from "./format";
import { itemText, modelName, toolTarget } from "./recordedText";
import { duration, readable, statusTone } from "./recordFacts";

const ITEM_GLYPHS: Record<ItemKind, IconGlyph> = {
  user: User,
  assistant: Sparkles,
  tool: Wrench,
  question: MessageQuestion,
  planReview: ListChecks,
  notice: CircleInfo,
  compaction: Archive,
};

function glyph(row: ObservationRow): IconGlyph {
  switch (row.kind) {
    case "run":
      return row.run.parentRunId ? Bot : Activity;
    case "invocation":
      return Cpu;
    case "attempt":
      return Server;
    case "toolAttempt":
      return Wrench;
    case "item":
      return ITEM_GLYPHS[row.item.kind];
    case "trace":
      return CircleInfo;
  }
}

function title(row: ObservationRow, t: Translate) {
  switch (row.kind) {
    case "run":
      return t(row.run.parentRunId ? "title.subagent" : "title.run");
    case "invocation":
      return t(
        row.call.origin === "independent" ? "title.auxiliary" : "title.model",
      );
    case "attempt":
      return t("title.endpoint");
    case "toolAttempt":
      return t("title.toolAttempt");
    case "item":
      return row.item.body.type === "tool"
        ? row.item.body.tool.name
        : t(`item.${row.item.kind}`);
    case "trace":
      return row.trace.summary;
  }
}

function tokens(usage: TokenUsage | undefined, t: Translate, fmt: Formatters) {
  if (usage?.input === undefined || usage.output === undefined) return;
  return t("usage.tokens", {
    input: fmt.compact(usage.input),
    output: fmt.compact(usage.output),
  });
}

function describe(row: ObservationRow, t: Translate, fmt: Formatters) {
  switch (row.kind) {
    case "run":
      return [row.run.taskLabel, modelName(row.run.model)];
    case "invocation":
      return [modelName(row.call.requested), tokens(row.call.usage, t, fmt)];
    case "attempt":
      return [modelName(row.attempt.actual), tokens(row.attempt.usage, t, fmt)];
    case "toolAttempt":
      return row.item.body.type === "tool"
        ? [row.item.body.tool.name, toolTarget(row.item.body)]
        : [];
    case "item":
      return [itemText(row.item.body)];
    case "trace":
      return [];
  }
}

// The row shows one line, but a screen reader hears all of it as the row's name.
const DETAIL_LENGTH = 240;

export function ObservationSummary({
  row,
  t,
  fmt,
}: {
  row: ObservationRow;
  t: Translate;
  fmt: Formatters;
}) {
  const { state, ordinary } = readable(row, t);
  const took = duration(row);
  const detail = describe(row, t, fmt).filter(Boolean).join(" · ");
  return (
    <RecordSummary
      icon={glyph(row)}
      title={title(row, t)}
      status={
        !ordinary && <RecordMeta tone={statusTone(row)}>{state}</RecordMeta>
      }
      time={
        <time dateTime={row.trace.occurredAt}>
          {fmt.clock(row.trace.occurredAt)}
        </time>
      }
      description={
        (detail || took !== undefined) && (
          <span style={{ display: "flex", gap: token.layout.contentGap }}>
            <span style={{ flex: 1, minWidth: 0 }}>
              <RecordExcerpt lines={1}>
                {detail.slice(0, DETAIL_LENGTH)}
              </RecordExcerpt>
            </span>
            {took !== undefined && (
              <span style={{ fontVariantNumeric: "tabular-nums" }}>
                {fmt.duration(took)}
              </span>
            )}
          </span>
        )
      }
    />
  );
}
