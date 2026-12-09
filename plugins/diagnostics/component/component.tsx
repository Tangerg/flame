import { useCallback, useEffect, useMemo, useState, type CSSProperties } from "react";
import * as token from "@flame/ui/tokens.stylex";
import {
  failureText,
  type PluginComponentProps,
  type TelemetrySnapshot,
  type SpanRow,
  type MetricRow,
  type LogRow,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import { Activity, Ellipsis, Refresh } from "@flame/icons/react";
import {
  Toolbar,
  Panel,
  PanelHeader,
  PanelSection,
  Dropdown,
  Hang,
  CodeBlock,
  Disclosure,
  EmptyState,
  Facts,
  Metadata,
  RecordGroup,
  RecordSummary,
  RecordBody,
  type Fact,
  ToggleButtonGroup,
  ToggleButton,
  Button,
  Tooltip,
  Icon,
  ListRow,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

type Signal = "spans" | "metrics" | "logs";
type Observation = SpanRow | MetricRow | LogRow;

const summaryMetadata: CSSProperties = {
  display: "inline-flex",
  flexWrap: "wrap",
  justifyContent: "flex-end",
  alignItems: "baseline",
  columnGap: token.space.s2,
  rowGap: token.space.s0_5,
  marginInlineStart: "auto",
  minWidth: 0,
  color: token.color.muted,
  fontSize: token.fontSize.uiSm,
  fontWeight: token.weight.regular,
  fontVariantNumeric: "tabular-nums",
};

function observationSummary(
  row: Observation,
  t: Translate,
  clock: Intl.DateTimeFormat,
  measure: Intl.NumberFormat,
) {
  if ("durationMillis" in row)
    return (
      <RecordSummary
        title={row.name}
        status={
          <span style={summaryMetadata}>
            {row.status === "error" && (
              <span style={{ color: token.color.dangerSoftForeground }}>
                {t("span.status.error")}
              </span>
            )}
            <bdi>
              {row.kind === "internal"
                ? t("duration.ms", { ms: measure.format(row.durationMillis) })
                : t("span.meta", {
                    ms: measure.format(row.durationMillis),
                    kind: row.kind,
                  })}
            </bdi>
          </span>
        }
      />
    );
  if ("severity" in row) {
    const time = new Date(row.timeMs);
    return (
      <RecordSummary
        title={
          row.body
            .split(/\r?\n/)
            .find((line) => line.trim())
            ?.trim() ?? row.severity
        }
        status={
          <span style={summaryMetadata}>
            <bdi>{row.severity}</bdi>
            <time dateTime={time.toISOString()}>{clock.format(time)}</time>
          </span>
        }
      />
    );
  }
  return (
    <RecordSummary
      title={row.name}
      description={row.description || undefined}
      status={<span style={summaryMetadata}>{t(`metric.kind.${row.kind}`)}</span>}
    />
  );
}

function DiagnosticsReport({
  snapshot,
  signal,
  t,
  locale,
}: {
  snapshot: TelemetrySnapshot;
  signal: Signal;
  t: Translate;
  locale: string;
}) {
  const rows = snapshot[signal];
  const clock = useMemo(
    () => new Intl.DateTimeFormat(locale, { timeStyle: "medium" }),
    [locale],
  );
  const moment = useMemo(
    () =>
      new Intl.DateTimeFormat(locale, {
        dateStyle: "medium",
        timeStyle: "medium",
      }),
    [locale],
  );
  // Span and histogram values are fractional milliseconds; two places keep them readable.
  const measure = useMemo(
    () => new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }),
    [locale],
  );
  if (!rows.length) {
    return (
      <EmptyState
        icon={Activity}
        size="compact"
        align="start"
        title={t("observations.empty.title")}
      />
    );
  }
  return (
    <RecordGroup
      variant="list"
      id="output"
      aria-label={t("observations.title")}
    >
      {rows.map((row) => (
        <ListRow key={`${signal}:${row.id}`} style={{ paddingBlock: token.space.s1 }}>
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger
                style={{ minBlockSize: "max(var(--control-height-sm), var(--control-target-min))" }}
              >
                {observationSummary(row, t, clock, measure)}
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                {"durationMillis" in row && (
                  <>
                    {row.statusMessage && (
                      <RecordBody>{row.statusMessage}</RecordBody>
                    )}
                    <Facts
                      values={[
                        [
                          t("fact.started"),
                          moment.format(new Date(row.startMs)),
                        ],
                        [
                          t("fact.duration"),
                          t("duration.ms", {
                            ms: measure.format(row.durationMillis),
                          }),
                        ],
                        [t("fact.trace"), row.traceId],
                        [t("fact.parentSpan"), row.parentSpanId],
                      ]}
                    />
                  </>
                )}
                {"severity" in row && (
                  <>
                    <RecordBody>{row.body}</RecordBody>
                    <Facts
                      values={[
                        [
                          t("fact.recorded"),
                          moment.format(new Date(row.timeMs)),
                        ],
                        [t("fact.trace"), row.traceId],
                        [t("fact.span"), row.spanId],
                      ]}
                    />
                  </>
                )}
                {"count" in row && (
                  <Facts
                    values={(["count", "sum", "p50", "p95", "avg"] as const)
                      .filter((key) => row[key] !== undefined)
                      .map(
                        (key) =>
                          [
                            t(`metric.${key}`),
                            row.unit &&
                            (key !== "count" || row.kind !== "histogram")
                              ? `${measure.format(row[key]!)} ${row.unit}`
                              : measure.format(row[key]!),
                          ] as Fact,
                      )}
                  />
                )}
                {Object.keys(row.attrs).length > 0 && (
                  <PanelSection title={t("attributes.title")}>
                    <Facts
                      values={Object.entries(row.attrs).map(([key, value]) => [
                        key,
                        String(value),
                      ])}
                    />
                  </PanelSection>
                )}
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
                        label={t("raw.label")}
                        language="json"
                        labels={{
                          copy: t("code.copy"),
                          wrap: t("code.wrap"),
                          unwrap: t("code.unwrap"),
                        }}
                      >
                        {JSON.stringify(row, null, 2)}
                      </CodeBlock>
                    </Disclosure.Body>
                  </Disclosure.Content>
                </Disclosure>
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        </ListRow>
      ))}
    </RecordGroup>
  );
}
type Read = {
  snapshot?: TelemetrySnapshot;
  error?: { operation: "read" | "clear"; cause: unknown };
};

export function Diagnostics({ context, locale }: PluginComponentProps) {
  const { telemetry, signal: componentSignal } = context;
  const t = useTranslator(CATALOGS, locale);
  const [signal, setSignal] = useState<Signal>("spans");
  const [read, setRead] = useState<Read>({});
  const refresh = useCallback(() => {
    try {
      componentSignal.throwIfAborted();
      setRead({ snapshot: telemetry.read() });
    } catch (error) {
      setRead((previous) => ({
        ...previous,
        error: { operation: "read", cause: error },
      }));
    }
  }, [telemetry, componentSignal]);
  useEffect(refresh, [refresh]);
  function clear() {
    try {
      componentSignal.throwIfAborted();
      telemetry.clear();
      setSignal("spans");
      setRead({});
      refresh();
    } catch (error) {
      setRead((previous) => ({
        ...previous,
        error: { operation: "clear", cause: error },
      }));
    }
  }
  const detail =
    read.error &&
    failureText(read.error.cause, t(`${read.error.operation}.failed`));
  return (
    <Panel
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
        <Toolbar
          label={t("controls.label")}
          actions={
            <>
              <Tooltip>
                <Button
                  aria-label={t("refresh")}
                  disabled={componentSignal.aborted}
                  onClick={refresh}
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={Refresh} size="md" />
                </Button>
                <Tooltip.Content>{t("refresh")}</Tooltip.Content>
              </Tooltip>
              <Dropdown>
                <Button
                  aria-label={t("actions.label")}
                  disabled={componentSignal.aborted}
                  variant="ghost"
                  isIconOnly
                >
                  <Icon glyph={Ellipsis} />
                </Button>
                <Dropdown.Popover
                  placement="bottom end"
                  aria-label={t("actions.label")}
                >
                  <Dropdown.Menu>
                    <Dropdown.Item variant="danger" onClick={clear}>
                      {t("actions.clear")}
                    </Dropdown.Item>
                  </Dropdown.Menu>
                </Dropdown.Popover>
              </Dropdown>
            </>
          }
        >
          <Hang>
            <ToggleButtonGroup
              aria-label={t("signal.label")}
              disallowEmptySelection
              value={[signal]}
              onValueChange={([value]) =>
                value !== undefined && setSignal(value as Signal)
              }
            >
              {(["spans", "metrics", "logs"] as const).map((value) => (
                <ToggleButton key={value} value={value}>
                  {read.snapshot
                    ? t("signal.count", {
                        signal: t(`signal.${value}`),
                        count: read.snapshot[value].length,
                      })
                    : t(`signal.${value}`)}
                </ToggleButton>
              ))}
            </ToggleButtonGroup>
          </Hang>
        </Toolbar>
      }
    >
      {detail && (
        <div role="alert">
          <RecordBody>{detail}</RecordBody>
        </div>
      )}
      {read.snapshot && (
        <>
          <Metadata
            role="status"
            className={read.error ? undefined : "sr-only"}
          >
            {t(read.error ? "observations.stale" : "observations.accepted")}
          </Metadata>
          <DiagnosticsReport
            snapshot={read.snapshot}
            signal={signal}
            t={t}
            locale={locale}
          />
        </>
      )}
    </Panel>
  );
}
