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
import type { UsageBucket, UsageSummary } from "@flame/runtime-client/wire";
import { providerDisplayName } from "@flame/ui/provider-labels";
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
  ListBox,
  Tooltip,
  Icon,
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
  observedAt: (iso: string) => string;
};

function makeFormatters(locale: string, t: Translate): Formatters {
  const number = new Intl.NumberFormat(locale);
  const dollars = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 6,
  });
  // Six places would round a nonzero sub-micro charge into a recorded zero.
  const tiny = new Intl.NumberFormat(locale, { maximumSignificantDigits: 6 });
  const observation = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
  });
  return {
    number: (value) =>
      value === undefined ? t("cost.notReported") : number.format(value),
    cost: (amount) =>
      amount === undefined
        ? t("cost.notReported")
        : amount !== 0 && Math.abs(amount) < 0.000001
          ? tiny.format(amount)
          : dollars.format(amount),
    observedAt: (iso) => observation.format(new Date(iso)),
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
type Grouping = (typeof GROUPS)[number];

// Bucket keys are open strings; only these Runtime classifications are relabeled.
const CLASSIFICATIONS: Partial<Record<Grouping, readonly string[]>> = {
  byOrigin: ["human", "model", "automatic"],
  byScope: ["run", "session", "unattached"],
};

function bucketIdentity(
  group: Grouping,
  key: string,
  t: Translate,
): { title: string; provider?: string } {
  if (group === "byProvider") return { title: providerDisplayName(key) };
  if (group === "byModel") {
    const separator = key.indexOf("/");
    if (separator > 0 && separator < key.length - 1) {
      return {
        title: key.slice(separator + 1),
        provider: providerDisplayName(key.slice(0, separator)),
      };
    }
  }
  return {
    title: CLASSIFICATIONS[group]?.includes(key)
      ? t(`bucket.${group}.${key}`)
      : key,
  };
}

function bucketCost(
  bucket: UsageBucket,
  fmt: Formatters,
  t: Translate,
): string {
  if (bucket.total.costUsd !== undefined)
    return t("bucket.costUsd", { cost: fmt.cost(bucket.total.costUsd) });
  if (bucket.recordedCostUsd !== undefined)
    return t("bucket.recordedCostUsd", {
      cost: fmt.cost(bucket.recordedCostUsd),
    });
  return t("cost.notReported");
}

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
  const grouping = group as Grouping;
  const buckets = report[grouping] ?? [];
  const query = filter.trim().toLocaleLowerCase();
  const matching = buckets
    .map((bucket) => ({ bucket, ...bucketIdentity(grouping, bucket.key, t) }))
    .filter(({ bucket, title, provider }) =>
      [bucket.key, title, provider].some((text) =>
        text?.toLocaleLowerCase().includes(query),
      ),
    );
  const compareSpend =
    matching.filter(({ bucket }) => (bucket.recordedCostUsd ?? 0) > 0).length >
    1;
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
        <RecordMeta>
          <span>
            {t("overview.observedAt", {
              time: fmt.observedAt(report.observedAt),
            })}
          </span>
          <span>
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
          </span>
        </RecordMeta>
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("accounting.title")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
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
                    `${fmt.number(report.coverage.reportedCalls)}/${fmt.number(report.coverage.calls)}`,
                  ],
                  [
                    t("fact.pricedAttempts"),
                    `${fmt.number(report.coverage.pricedCalls)}/${fmt.number(report.coverage.calls)}`,
                  ],
                  [
                    t("fact.inProgress"),
                    fmt.number(report.coverage.startedCalls),
                  ],
                  [
                    t("fact.outcomeUnknown"),
                    fmt.number(report.coverage.unknownCalls),
                  ],
                  [t("fact.sessions"), fmt.number(report.sessions)],
                  [t("fact.runs"), fmt.number(report.runs)],
                ]}
              />
              <Metadata>{t("accounting.note")}</Metadata>
            </Disclosure.Body>
          </Disclosure.Content>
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
            {matching.map(({ bucket, title, provider }) => (
              <ListRow key={bucket.key}>
                <RecordHeading
                  title={title}
                  actions={
                    <MetricValue>{bucketCost(bucket, fmt, t)}</MetricValue>
                  }
                  description={
                    <RecordMeta>
                      {provider && report.byProvider.length > 1 && (
                        <span>{provider}</span>
                      )}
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
                              tokensExact(bucket.coverage)
                                ? "bucket.input"
                                : "bucket.knownInput",
                              {
                                count: bucket.total.inputTokens ?? 0,
                                tokens: fmt.number(
                                  bucket.total.inputTokens ?? 0,
                                ),
                              },
                            )}
                          </span>
                          <span>
                            {t(
                              tokensExact(bucket.coverage)
                                ? "bucket.output"
                                : "bucket.knownOutput",
                              {
                                count: bucket.total.outputTokens ?? 0,
                                tokens: fmt.number(
                                  bucket.total.outputTokens ?? 0,
                                ),
                              },
                            )}
                          </span>
                        </>
                      )}
                    </RecordMeta>
                  }
                />
                {compareSpend &&
                  bucket.recordedCostUsd !== undefined &&
                  report.recordedCostUsd !== undefined &&
                  report.recordedCostUsd > 0 && (
                    <ShareBar
                      value={bucket.recordedCostUsd}
                      total={report.recordedCostUsd}
                    />
                  )}
                <Disclosure>
                  <Disclosure.Heading>
                    <Disclosure.Trigger>
                      {t("bucket.details")}
                      <Disclosure.Indicator />
                    </Disclosure.Trigger>
                  </Disclosure.Heading>
                  <Disclosure.Content>
                    <Disclosure.Body>
                      <Facts
                        values={[
                          [
                            t("fact.knownCost"),
                            fmt.cost(bucket.recordedCostUsd),
                          ],
                          [
                            t("fact.usagePerAttempts"),
                            `${fmt.number(bucket.coverage.reportedCalls)}/${fmt.number(bucket.coverage.calls)}`,
                          ],
                          [
                            t("fact.pricedPerAttempts"),
                            `${fmt.number(bucket.coverage.pricedCalls)}/${fmt.number(bucket.coverage.calls)}`,
                          ],
                          ...FIELDS.map(
                            (key) =>
                              [
                                t(tokenFact(key, bucket.coverage)),
                                fmt.number(
                                  bucket.total[key] ??
                                    (bucket.coverage.reportedCalls > 0
                                      ? 0
                                      : undefined),
                                ),
                              ] as const,
                          ),
                        ]}
                      />
                    </Disclosure.Body>
                  </Disclosure.Content>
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
                <Button onClick={clearFilter} variant="tertiary" size="sm">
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
  const fmt = useMemo(() => makeFormatters(locale, t), [locale, t]);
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
              <Tooltip>
                <Button
                  aria-label={t("refresh")}
                  onClick={() => void refresh()}
                  variant="ghost"
                  isIconOnly
                  isPending={read.loading}
                  size="md"
                >
                  <Icon glyph={Refresh} size="md" />
                </Button>
                <Tooltip.Content>{t("refresh")}</Tooltip.Content>
              </Tooltip>
            }
          >
            <Hang>
              <Select
                value={period.value}
                onValueChange={(value) =>
                  setPeriod(PERIODS.find((item) => item.value === value)!)
                }
                items={PERIODS.map(({ value }) => ({
                  value,
                  label: t(`period.${value}`),
                }))}
              >
                <Select.Trigger aria-label={t("period.label")}>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {(option) => (
                      <ListBox.Item
                        id={option.value}
                        textValue={option.label}
                        disabled={option.disabled}
                      >
                        {option.label}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    )}
                  </ListBox>
                </Select.Popover>
              </Select>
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
                  <SearchField value={filter} onClear={() => setFilter("")}>
                    <SearchField.Group>
                      <SearchField.SearchIcon />
                      <SearchField.Input
                        ref={filterInput}
                        id="filter"
                        aria-label={t("filter.label")}
                        placeholder={t("filter.placeholder")}
                        onChange={(event) => setFilter(event.target.value)}
                      />
                      <SearchField.ClearButton aria-label={t("filter.clear")} />
                    </SearchField.Group>
                  </SearchField>
                }
              >
                <Select
                  value={group}
                  onValueChange={(value) => value !== null && setGroup(value)}
                  items={GROUPS.map((value) => ({
                    value,
                    label: t(`group.${value}`),
                  }))}
                >
                  <Select.Trigger aria-label={t("group.label")}>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {(option) => (
                        <ListBox.Item
                          id={option.value}
                          textValue={option.label}
                          disabled={option.disabled}
                        >
                          {option.label}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      )}
                    </ListBox>
                  </Select.Popover>
                </Select>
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
