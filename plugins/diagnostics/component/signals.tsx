import { Fragment, type CSSProperties, type ReactNode } from "react";
import {
  codeLabels,
  type LogRow,
  type MetricRow,
  type SpanRow,
  type TelemetryAttributes,
  type TelemetrySnapshot,
  type Translate,
} from "@flame/component-sdk";
import {
  CodeBlock,
  Disclosure,
  Facts,
  RecordBody,
  RecordExcerpt,
  ReportTable,
  useTableSort,
  type Fact,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import type { Formatters } from "./format";

const quiet: CSSProperties = { color: token.color.muted };
const failed: CSSProperties = { color: token.color.dangerSoftForeground };

export const SIGNALS = ["spans", "metrics", "logs"] as const;
export type Signal = (typeof SIGNALS)[number];

type SpanColumn = "name" | "startMs" | "durationMillis";

const STATISTICS = ["avg", "p95"] as const;
type MetricColumn = "name" | "count" | (typeof STATISTICS)[number];

const LEVELS = ["DEBUG", "INFO", "WARN", "ERROR"];
type LogColumn = "body" | "level" | "timeMs";

interface Shared {
  /** Every span read, whether or not the search shows it. */
  spans: readonly SpanRow[];
  t: Translate;
  fmt: Formatters;
}

export function Records({
  signal,
  found,
  empty,
  locale,
  ...shared
}: Shared & {
  signal: Signal;
  found: TelemetrySnapshot;
  empty: ReactNode;
  locale: string;
}) {
  // Held here, so a table keeps its order while another signal or no match shows.
  const spans = useTableSort(
    found.spans,
    (span, name: SpanColumn) => (name === "name" ? title(span) : span[name]),
    { fallback: { column: "startMs", direction: "descending" }, locale },
  );
  const metrics = useTableSort(
    found.metrics,
    (metric, name: MetricColumn) => metric[name],
    { fallback: { column: "name", direction: "ascending" }, locale },
  );
  const logs = useTableSort(
    found.logs,
    (log, name: LogColumn) =>
      name === "level" ? LEVELS.indexOf(log.severity) : log[name],
    { fallback: { column: "timeMs", direction: "descending" }, locale },
  );
  if (found[signal].length === 0) return empty;
  if (signal === "spans") return <Spans sorted={spans} {...shared} />;
  if (signal === "metrics") return <Metrics sorted={metrics} {...shared} />;
  return <Logs sorted={logs} {...shared} />;
}

function Spans({
  sorted,
  spans,
  t,
  fmt,
}: Shared & {
  sorted: ReturnType<typeof useTableSort<SpanRow, SpanColumn>>;
}) {
  return (
    <ReportTable
      label={t("signal.spans")}
      rows={sorted.rows}
      rowKey={(span) => span.id}
      name={{
        label: t("column.name"),
        ...sorted.column("name"),
        render: (span) => (
          <>
            <Identifier name={title(span)} />
            {span.status === "error" && (
              <>
                {"\u2002"}
                <span style={failed}>{t("span.status.error")}</span>
              </>
            )}
          </>
        ),
      }}
      columns={[
        {
          label: t("fact.started"),
          numeric: true,
          ...sorted.column("startMs"),
          render: (span) => fmt.clock(span.startMs),
        },
        {
          label: t("fact.duration"),
          numeric: true,
          ...sorted.column("durationMillis"),
          render: (span) => fmt.duration(span.durationMillis),
        },
      ]}
      details={(span) => (
        <SpanDetails span={span} spans={spans} t={t} fmt={fmt} />
      )}
    />
  );
}

function SpanDetails({ span, spans, t, fmt }: Shared & { span: SpanRow }) {
  return (
    <>
      {span.statusMessage && <RecordBody>{span.statusMessage}</RecordBody>}
      <Facts
        values={[
          [t("fact.started"), fmt.moment(span.startMs)],
          [t("fact.trace"), span.traceId],
          [t("fact.parentSpan"), titleOf(span.parentSpanId, spans)],
          ...attributeFacts(span.attrs),
        ]}
      />
      <RawRecord record={span} t={t} />
    </>
  );
}

function Metrics({
  sorted,
  t,
  fmt,
}: Shared & {
  sorted: ReturnType<typeof useTableSort<MetricRow, MetricColumn>>;
}) {
  return (
    <ReportTable
      label={t("signal.metrics")}
      rows={sorted.rows}
      rowKey={(metric) => metric.id}
      name={{
        label: t("column.name"),
        ...sorted.column("name"),
        render: (metric) => (
          <>
            <Identifier name={metric.name} />
            {Object.values(metric.attrs).map((value, index) => (
              <Fragment key={index}>
                {"\u2002"}
                <span style={quiet}>{String(value)}</span>
              </Fragment>
            ))}
          </>
        ),
      }}
      columns={[
        {
          numeric: true,
          label: t("metric.count"),
          ...sorted.column("count"),
          render: (metric) =>
            metric.kind === "histogram"
              ? fmt.count(metric.count)
              : fmt.amount(metric.count, metric.unit),
        },
        ...STATISTICS.map((name) => ({
          label: t(`metric.${name}`),
          numeric: true,
          ...sorted.column(name),
          render: (metric: MetricRow) => amount(metric, name, fmt),
        })),
      ]}
      details={(metric) => (
        <>
          {metric.description && <RecordBody>{metric.description}</RecordBody>}
          <Facts
            values={[
              ...(metric.kind === "histogram"
                ? (["p50", "sum"] as const).map((name): Fact => [
                    t(`metric.${name}`),
                    amount(metric, name, fmt),
                  ])
                : []),
              ...attributeFacts(metric.attrs),
            ]}
          />
          <RawRecord record={metric} t={t} />
        </>
      )}
    />
  );
}

const LEVEL_COLOR: Record<string, string> = {
  ERROR: token.color.dangerSoftForeground,
  WARN: token.color.warningSoftForeground,
};

function Logs({
  sorted,
  spans,
  t,
  fmt,
}: Shared & {
  sorted: ReturnType<typeof useTableSort<LogRow, LogColumn>>;
}) {
  return (
    <ReportTable
      label={t("signal.logs")}
      rows={sorted.rows}
      rowKey={(log) => log.id}
      name={{
        label: t("column.message"),
        ...sorted.column("body"),
        fluid: true,
        render: (log) => (
          <RecordExcerpt>
            {log.body.trim().split(/\r?\n/, 1)[0] || log.severity}
          </RecordExcerpt>
        ),
      }}
      columns={[
        {
          label: t("column.level"),
          ...sorted.column("level"),
          render: (log) => (
            <span
              style={{ color: LEVEL_COLOR[log.severity] ?? token.color.muted }}
            >
              {log.severity}
            </span>
          ),
        },
        {
          label: t("fact.recorded"),
          numeric: true,
          ...sorted.column("timeMs"),
          render: (log) => fmt.clock(log.timeMs),
        },
      ]}
      details={(log) => (
        <>
          <RecordBody>{log.body.trim()}</RecordBody>
          <Facts
            values={[
              [t("fact.recorded"), fmt.moment(log.timeMs)],
              [t("fact.trace"), log.traceId],
              [t("fact.span"), titleOf(log.spanId, spans)],
              ...attributeFacts(log.attrs),
            ]}
          />
          <RawRecord record={log} t={t} />
        </>
      )}
    />
  );
}

/** Undefined for a counter, which only adds up. */
function amount(
  metric: MetricRow,
  name: "avg" | "p50" | "p95" | "sum",
  fmt: Formatters,
) {
  const value = metric[name];
  return value === undefined ? undefined : fmt.amount(value, metric.unit);
}

/** A dotted name, which wraps between its parts instead of within a word. */
function Identifier({ name }: { name: string }) {
  return name.split(".").map((part, index) => (
    <Fragment key={index}>
      {index > 0 && (
        <>
          .<wbr />
        </>
      )}
      {part}
    </Fragment>
  ));
}

/** A call's method. Its span name only puts the protocol in front of that. */
function title({ name, attrs }: SpanRow) {
  return String(attrs["rpc.method"] ?? name);
}

function titleOf(id: string | undefined, spans: readonly SpanRow[]) {
  const span = spans.find((span) => span.id === id);
  return span ? title(span) : id;
}

function attributeFacts(attrs: TelemetryAttributes): Fact[] {
  return Object.entries(attrs).map(([key, value]) => [key, String(value)]);
}

function RawRecord({
  record,
  t,
}: {
  record: SpanRow | MetricRow | LogRow;
  t: Translate;
}) {
  return (
    <Disclosure summary={t("raw.title")}>
      <CodeBlock label={t("raw.title")} language="json" labels={codeLabels(t)}>
        {JSON.stringify(record, null, 2)}
      </CodeBlock>
    </Disclosure>
  );
}
