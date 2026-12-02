import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  failureText,
  type PluginComponentProps,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import { ChartColumn, Refresh } from "@flame/icons/react";
import type { UsageSummary } from "@flame/runtime-client/wire";
import {
  Panel,
  PanelHeader,
  PanelSection,
  ListRow,
  RecordHeading,
  RecordMeta,
  Facts,
  ShareBar,
  MetricValue,
  Button,
  IconButton,
  Disclosure,
  RecordGroup,
  EmptyState,
  Metadata,
  SearchField,
  FilterBar,
  Hang,
  Select,
  Stats,
  Toolbar,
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

type Formatters = {
  number: (value?: number) => string;
  cost: (amount?: number) => string;
};

function makeFormatters(locale: string, t: Translate): Formatters {
  const number = new Intl.NumberFormat(locale);
  const dollars = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 6,
  });
  // Six places would round a nonzero sub-micro charge into a recorded zero.
  const tiny = new Intl.NumberFormat(locale, { maximumSignificantDigits: 6 });
  return {
    number: (value) => (value === undefined ? t("cost.notReported") : number.format(value)),
    cost: (amount) =>
      amount === undefined
        ? t("cost.notReported")
        : amount !== 0 && Math.abs(amount) < 0.000001
          ? tiny.format(amount)
          : dollars.format(amount),
  };
}

const FIELDS = [
  "inputTokens",
  "outputTokens",
  "cacheReadTokens",
  "cacheWriteTokens",
  "reasoningTokens",
] as const;

// Token totals sum reported usage only, so they are exact once every attempt reported.
function tokensExact(coverage: { calls: number; reportedCalls: number }) {
  return coverage.reportedCalls === coverage.calls;
}

function tokenFact(
  field: (typeof FIELDS)[number],
  coverage: { calls: number; reportedCalls: number },
) {
  return tokensExact(coverage) ? `fact.tokens.${field}` : `fact.known.${field}`;
}

const GROUPS = [
  "byProvider",
  "byModel",
  "byDay",
  "byOrigin",
  "byScope",
] as const;

// Bucket keys are open strings; only these Runtime classifications are relabeled.
const CLASSIFICATIONS: Partial<
  Record<(typeof GROUPS)[number], readonly string[]>
> = {
  byOrigin: ["human", "model", "automatic"],
  byScope: ["run", "session", "unattached"],
};

function UsageReport({
  report,
  group,
  filter,
  clearFilter,
  controls,
  t,
  fmt,
}: {
  report: UsageSummary;
  group: string;
  filter: string;
  clearFilter: () => void;
  controls: ReactNode;
  t: Translate;
  fmt: Formatters;
}) {
  const grouping = group as (typeof GROUPS)[number];
  const buckets = report[grouping] ?? [];
  const classifications = CLASSIFICATIONS[grouping] ?? [];
  const label = (key: string) =>
    classifications.includes(key) ? t(`bucket.${grouping}.${key}`) : key;
  const query = filter.trim().toLocaleLowerCase();
  const matching = buckets.filter((bucket) =>
    [bucket.key, label(bucket.key)].some((text) =>
      text.toLocaleLowerCase().includes(query),
    ),
  );
  // ModelUsage omits zero fields. Coverage says whether the zero has evidence.
  const implicitTokens = report.coverage.reportedCalls > 0 ? 0 : undefined;
  return (
    <>
      <PanelSection title={t("overview.title")}>
        <Stats
          id="totals"
          aria-label={t("totals.label")}
          values={[
            report.total.costUsd === undefined
              ? [t("fact.knownSubtotal"), fmt.cost(report.recordedCostUsd)]
              : [t("fact.totalCost"), fmt.cost(report.total.costUsd)],
            [
              t(tokenFact("inputTokens", report.coverage)),
              fmt.number(report.total.inputTokens ?? implicitTokens),
            ],
            [
              t(tokenFact("outputTokens", report.coverage)),
              fmt.number(report.total.outputTokens ?? implicitTokens),
            ],
          ]}
        />
        <Metadata>
          {t(
            report.coverage.reportedCalls === report.coverage.calls &&
              report.coverage.pricedCalls === report.coverage.calls
              ? "overview.attempts"
              : "overview.summary",
            {
              count: report.coverage.calls,
              calls: fmt.number(report.coverage.calls),
              reported: fmt.number(report.coverage.reportedCalls),
              priced: fmt.number(report.coverage.pricedCalls),
            },
          )}
        </Metadata>
        <Disclosure title={t("accounting.title")}>
          <Facts
            values={[
              [t("fact.knownSubtotal"), fmt.cost(report.recordedCostUsd)],
              [t("fact.totalCost"), fmt.cost(report.total.costUsd)],
              ...FIELDS.map(
                (key) =>
                  [
                    t(tokenFact(key, report.coverage)),
                    fmt.number(report.total[key] ?? implicitTokens),
                  ] as const,
              ),
              [t("fact.attempts"), fmt.number(report.coverage.calls)],
              [
                t("fact.usageRecorded"),
                `${report.coverage.reportedCalls}/${report.coverage.calls}`,
              ],
              [
                t("fact.pricedAttempts"),
                `${report.coverage.pricedCalls}/${report.coverage.calls}`,
              ],
              [t("fact.inProgress"), fmt.number(report.coverage.startedCalls)],
              [
                t("fact.outcomeUnknown"),
                fmt.number(report.coverage.unknownCalls),
              ],
              [t("fact.sessions"), fmt.number(report.sessions)],
              [t("fact.runs"), fmt.number(report.runs)],
            ]}
          />
          <Metadata>{t("accounting.note")}</Metadata>
        </Disclosure>
      </PanelSection>
      <PanelSection
        id="breakdown"
        aria-label={t("breakdown.title")}
        title={t("breakdown.title")}
      >
        {controls}
        <div id="empty" hidden={report.coverage.calls !== 0}>
          <EmptyState
            icon={ChartColumn}
            size="compact"
            title={t("empty.title")}
          />
        </div>
        {report.coverage.calls !== 0 && matching.length > 0 && (
          <RecordGroup variant="list" aria-label={t("breakdown.group")}>
            {matching.map((bucket) => (
              <ListRow key={bucket.key}>
                <RecordHeading
                  title={label(bucket.key)}
                  actions={
                    <MetricValue>
                      {t("bucket.costUsd", {
                        cost: fmt.cost(bucket.recordedCostUsd),
                      })}
                    </MetricValue>
                  }
                  description={
                    <RecordMeta>
                      <span>
                        {t("bucket.attempts", {
                          count: bucket.coverage.calls,
                          calls: fmt.number(bucket.coverage.calls),
                        })}
                      </span>
                      {bucket.coverage.reportedCalls > 0 && (
                        <>
                          <span>
                            {t(
                              tokensExact(bucket.coverage) ? "bucket.input" : "bucket.knownInput",
                              {
                                count: bucket.total.inputTokens ?? 0,
                                tokens: fmt.number(bucket.total.inputTokens ?? 0),
                              },
                            )}
                          </span>
                          <span>
                            {t(
                              tokensExact(bucket.coverage) ? "bucket.output" : "bucket.knownOutput",
                              {
                                count: bucket.total.outputTokens ?? 0,
                                tokens: fmt.number(bucket.total.outputTokens ?? 0),
                              },
                            )}
                          </span>
                        </>
                      )}
                    </RecordMeta>
                  }
                />
                {bucket.recordedCostUsd !== undefined &&
                  report.recordedCostUsd !== undefined &&
                  report.recordedCostUsd > 0 && (
                    <ShareBar
                      value={bucket.recordedCostUsd}
                      total={report.recordedCostUsd}
                    />
                  )}
                <Disclosure title={t("bucket.details")}>
                  <Facts
                    values={[
                      [t("fact.knownCost"), fmt.cost(bucket.recordedCostUsd)],
                      [
                        t("fact.usagePerAttempts"),
                        `${bucket.coverage.reportedCalls}/${bucket.coverage.calls}`,
                      ],
                      [
                        t("fact.pricedPerAttempts"),
                        `${bucket.coverage.pricedCalls}/${bucket.coverage.calls}`,
                      ],
                      ...FIELDS.map(
                        (key) =>
                          [
                            t(tokenFact(key, bucket.coverage)),
                            fmt.number(
                              bucket.total[key] ?? (bucket.coverage.reportedCalls > 0 ? 0 : undefined),
                            ),
                          ] as const,
                      ),
                    ]}
                  />
                </Disclosure>
              </ListRow>
            ))}
          </RecordGroup>
        )}
        {report.coverage.calls !== 0 && matching.length === 0 && (
          <EmptyState
            size="compact"
            title={t("breakdown.empty.title")}
            action={
              query && (
                <Button size="sm" variant="soft" onClick={clearFilter}>
                  {t("filter.clear")}
                </Button>
              )
            }
          />
        )}
      </PanelSection>
    </>
  );
}

const PERIODS = [
  { value: "all", query: {} },
  { value: "30", query: { sinceDays: 30 } },
  { value: "7", query: { sinceDays: 7 } },
] as const;
type Period = (typeof PERIODS)[number];
type Read = {
  loading: boolean;
  accepted?: { report: UsageSummary; period: Period };
  error?: { cause: unknown };
};

export function Usage({ context, locale }: PluginComponentProps) {
  const { runtime, track, signal: componentSignal } = context;
  const t = useTranslator(CATALOGS, locale);
  const fmt = useMemo(
    () => makeFormatters(locale, t),
    [locale, t],
  );
  const [group, setGroup] = useState("byProvider");
  const [filter, setFilter] = useState("");
  const filterInput = useRef<HTMLInputElement>(null);
  const [period, setPeriod] = useState<Period>(PERIODS[0]);
  const [read, setRead] = useState<Read>({ loading: true });
  const reading = useRef<AbortController>(undefined);
  const refresh = useCallback(async () => {
    reading.current?.abort();
    const controller = new AbortController();
    reading.current = controller;
    const signal = AbortSignal.any([componentSignal, controller.signal]);
    setRead((previous) => ({ ...previous, loading: true, error: undefined }));
    try {
      const report = await track(() =>
        runtime.usage.summary(period.query, signal),
      );
      if (!signal.aborted)
        setRead({ loading: false, accepted: { report, period } });
    } catch (error) {
      if (!signal.aborted)
        setRead((previous) => ({
          ...previous,
          loading: false,
          error: { cause: error },
        }));
    }
  }, [runtime, track, componentSignal, period]);
  useEffect(() => {
    void refresh();
    return () => reading.current?.abort();
  }, [refresh]);
  return (
    <Panel
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
        <>
          <Toolbar
            label={t("scope.label")}
            actions={
              <IconButton
                icon={Refresh}
                aria-label={t("refresh")}
                size="md"
                pending={read.loading}
                onClick={() => void refresh()}
              />
            }
          >
            <Hang>
              <Select
                size="lg"
                label={t("period.label")}
                value={period.value}
                options={PERIODS.map(({ value }) => ({
                  value,
                  label: t(`period.${value}`),
                }))}
                onValueChange={(value) =>
                  setPeriod(PERIODS.find((item) => item.value === value)!)
                }
              />
            </Hang>
          </Toolbar>
          {read.loading && (
            <Metadata role="status">{t("status.reading")}</Metadata>
          )}
          {read.error && (
            <Metadata role="alert">
              {t("status.error", {
                error: failureText(read.error.cause, t("read.failed")),
              })}
            </Metadata>
          )}
          {read.accepted &&
            (read.loading || read.error || read.accepted.period !== period) && (
              <Metadata role="status">
                {t(`status.stale.${read.accepted.period.value}`)}
              </Metadata>
            )}
        </>
      }
    >
      {read.accepted && (
        <>
          {!read.loading && !read.error && read.accepted.period === period && (
            <Metadata role="status" className="sr-only">
              {t("status.loaded", {
                period: t(`period.${read.accepted.period.value}`),
              })}
            </Metadata>
          )}
          <UsageReport
            report={read.accepted.report}
            group={group}
            filter={filter}
            clearFilter={() => {
              setFilter("");
              filterInput.current?.focus();
            }}
            controls={
              <FilterBar
                label={t("controls.label")}
                search={
                  <SearchField
                    ref={filterInput}
                    size="lg"
                    id="filter"
                    aria-label={t("filter.label")}
                    placeholder={t("filter.placeholder")}
                    value={filter}
                    onChange={(event) => setFilter(event.target.value)}
                    onClear={() => setFilter("")}
                    clearLabel={t("filter.clear")}
                  />
                }
              >
                <Select
                  size="lg"
                  label={t("group.label")}
                  value={group}
                  onValueChange={setGroup}
                  options={GROUPS.map((value) => ({
                    value,
                    label: t(`group.${value}`),
                  }))}
                />
              </FilterBar>
            }
            t={t}
            fmt={fmt}
          />
        </>
      )}
    </Panel>
  );
}
