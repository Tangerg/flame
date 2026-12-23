import { Fragment, type CSSProperties, type ReactNode } from "react";
import type {
  LogRow,
  MetricRow,
  SpanRow,
  TelemetryAttributes,
  TelemetrySnapshot,
  Translate,
} from "@flame/component-sdk";
import {
  CodeBlock,
  Disclosure,
  Facts,
  RecordBody,
  RecordExcerpt,
  Table,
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
    <Table label={t("signal.spans")}>
      <Table.Header>
        <Table.Column isRowHeader {...sorted.column("name")}>
          {t("column.name")}
        </Table.Column>
        <Table.Column numeric {...sorted.column("startMs")}>
          {t("fact.started")}
        </Table.Column>
        <Table.Column numeric {...sorted.column("durationMillis")}>
          {t("fact.duration")}
        </Table.Column>
      </Table.Header>
      <Table.Body>
        {sorted.rows.map((span) => (
          <Table.Row
            key={span.id}
            details={<SpanDetails span={span} spans={spans} t={t} fmt={fmt} />}
          >
            <Table.RowHeader>
              <Identifier name={title(span)} />
              {span.status === "error" && (
                <>
                  {"\u2002"}
                  <span style={failed}>{t("span.status.error")}</span>
                </>
              )}
            </Table.RowHeader>
            <Table.Cell numeric>{fmt.clock(span.startMs)}</Table.Cell>
            <Table.Cell numeric>{fmt.duration(span.durationMillis)}</Table.Cell>
          </Table.Row>
        ))}
      </Table.Body>
    </Table>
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
    <Table label={t("signal.metrics")}>
      <Table.Header>
        <Table.Column isRowHeader {...sorted.column("name")}>
          {t("column.name")}
        </Table.Column>
        <Table.Column numeric {...sorted.column("count")}>
          {t("metric.count")}
        </Table.Column>
        {STATISTICS.map((name) => (
          <Table.Column key={name} numeric {...sorted.column(name)}>
            {t(`metric.${name}`)}
          </Table.Column>
        ))}
      </Table.Header>
      <Table.Body>
        {sorted.rows.map((metric) => (
          <Table.Row
            key={metric.id}
            details={
              <>
                {metric.description && (
                  <RecordBody>{metric.description}</RecordBody>
                )}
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
            }
          >
            <Table.RowHeader>
              <Identifier name={metric.name} />
              {Object.values(metric.attrs).map((value, index) => (
                <Fragment key={index}>
                  {"\u2002"}
                  <span style={quiet}>{String(value)}</span>
                </Fragment>
              ))}
            </Table.RowHeader>
            <Table.Cell numeric>
              {metric.kind === "histogram"
                ? fmt.count(metric.count)
                : fmt.amount(metric.count, metric.unit)}
            </Table.Cell>
            {STATISTICS.map((name) => (
              <Table.Cell key={name} numeric>
                {amount(metric, name, fmt)}
              </Table.Cell>
            ))}
          </Table.Row>
        ))}
      </Table.Body>
    </Table>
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
    <Table label={t("signal.logs")}>
      <Table.Header>
        <Table.Column isRowHeader {...sorted.column("body")}>
          {t("column.message")}
        </Table.Column>
        <Table.Column {...sorted.column("level")}>
          {t("column.level")}
        </Table.Column>
        <Table.Column numeric {...sorted.column("timeMs")}>
          {t("fact.recorded")}
        </Table.Column>
      </Table.Header>
      <Table.Body>
        {sorted.rows.map((log) => (
          <Table.Row
            key={log.id}
            details={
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
            }
          >
            <Table.RowHeader fluid>
              <RecordExcerpt>
                {log.body.trim().split(/\r?\n/, 1)[0] || log.severity}
              </RecordExcerpt>
            </Table.RowHeader>
            <Table.Cell>
              <span
                style={{
                  color: LEVEL_COLOR[log.severity] ?? token.color.muted,
                }}
              >
                {log.severity}
              </span>
            </Table.Cell>
            <Table.Cell numeric>{fmt.clock(log.timeMs)}</Table.Cell>
          </Table.Row>
        ))}
      </Table.Body>
    </Table>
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
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("raw.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <CodeBlock
            label={t("raw.title")}
            language="json"
            labels={{
              copy: t("code.copy"),
              wrap: t("code.wrap"),
              unwrap: t("code.unwrap"),
            }}
          >
            {JSON.stringify(record, null, 2)}
          </CodeBlock>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
