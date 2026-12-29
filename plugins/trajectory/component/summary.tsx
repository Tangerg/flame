import type { ReactElement } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Activity,
  Bot,
  CircleInfo,
  Cpu,
  Fold,
  ListChecks,
  MessageQuestion,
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
  compaction: Fold,
};

function glyph(row: ObservationRow): IconGlyph {
  switch (row.kind) {
    case "run":
      return row.run.parentRunId ? Bot : Activity;
    case "modelCall":
      return Cpu;
    case "toolAttempt":
      return Wrench;
    case "item":
      return ITEM_GLYPHS[row.item.kind];
    case "trace":
      return CircleInfo;
  }
}

function title(row: ObservationRow, t: Translate): string {
  switch (row.kind) {
    case "run":
      return t(row.run.parentRunId ? "title.subagent" : "title.run");
    case "modelCall":
      return t(
        row.call.use === "interaction" ? "title.model" : "title.auxiliary",
      );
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
  if (!usage) return;
  return t("usage.tokens", {
    input: fmt.compact(usage.input),
    output: fmt.compact(usage.output),
  });
}

function describe(
  row: ObservationRow,
  t: Translate,
  fmt: Formatters,
): (string | undefined)[] {
  switch (row.kind) {
    case "run":
      return [row.run.taskLabel, modelName(row.run.model)];
    case "modelCall":
      return [modelName(row.call.requested), tokens(row.call.tokens, t, fmt)];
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
  time,
  row,
  t,
  fmt,
}: {
  time: ReactElement;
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
      time={time}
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
