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
import type {
  UsageBucket,
  UsageReport as Report,
  UsageDimension,
  UsageCoverage,
} from "@flame/runtime-client/wire";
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
  number: (value?: number | string) => string;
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
      value === undefined
        ? t("cost.notReported")
        : number.format(typeof value === "string" ? BigInt(value) : value),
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
  "input",
  "output",
  "cacheRead",
  "cacheWrite",
  "reasoning",
] as const;
function tokensExact(coverage: UsageCoverage) {
  return coverage.missing === 0 && coverage.reported > 0;
}
function tokenFact(field: (typeof FIELDS)[number], coverage: UsageCoverage) {
  return tokensExact(coverage)
    ? `fact.tokens.${field}Tokens`
    : `fact.known.${field}Tokens`;
}
const GROUPS = [
  "byProvider",
  "byModel",
  "byDay",
  "byOrigin",
  "bySession",
  "byProject",
] as const;
type Grouping = (typeof GROUPS)[number];
const dimensions: Record<Grouping, UsageDimension[]> = {
  byProvider: ["provider"],
  byModel: ["provider", "model"],
  byDay: ["day"],
  byOrigin: ["origin"],
  bySession: ["session"],
  byProject: ["project"],
};
function bucketIdentity(group: Grouping, bucket: UsageBucket, t: Translate) {
  const { provider, model, origin } = bucket;
  const key = [
    provider,
    model,
    bucket.day,
    origin,
    bucket.sessionId,
    bucket.projectId,
  ]
    .filter(Boolean)
    .join("/");
  if (group === "byModel" && model && provider)
    return { key, title: model, provider: providerDisplayName(provider) };
  if (group === "byProvider" && provider)
    return { key, title: providerDisplayName(provider) };
  const title =
    origin && ["human", "model", "automatic"].includes(origin)
      ? t(`bucket.byOrigin.${origin}`)
      : key || t("bucket.unattached");
  return { key, title };
}
function usdEstimate(bucket: UsageBucket) {
  const usd = bucket.estimated.find((value) => value.currency === "USD");
  return usd ? Number(usd.amount) : undefined;
}
function bucketCost(bucket: UsageBucket, fmt: Formatters, t: Translate) {
  const amounts = [
    ...bucket.cost.map((value) => `${value.amount} ${value.currency}`),
    ...bucket.estimated.map((value) =>
      t("bucket.estimated", {
        cost:
          value.currency === "USD"
            ? fmt.cost(Number(value.amount))
            : value.amount,
        currency: value.currency,
      }),
    ),
  ];
  return amounts.join(" · ") || t("cost.notReported");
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
  report: Report;
  group: Grouping;
  filter: string;
  clearFilter: () => void;
  controls: ReactNode;
  t: Translate;
  fmt: Formatters;
}) {
  const { items: buckets, totals } = report;
  const estimate = usdEstimate(totals);
  const query = filter.trim().toLocaleLowerCase();
  const matching = buckets
    .map((bucket) => ({
      bucket,
      ...bucketIdentity(group, bucket, t),
      estimate: usdEstimate(bucket),
    }))
    .filter(({ key, title, provider }) =>
      [key, title, provider].some((text) =>
        text?.toLocaleLowerCase().includes(query),
      ),
    );
  const compareSpend =
    matching.filter(({ estimate }) => (estimate ?? 0) > 0).length > 1;
  return (
    <>
      <PanelSection title={t("overview.title")}>
        <Stats
          id="totals"
          aria-label={t("totals.label")}
          values={[
            [t("fact.knownSubtotal"), bucketCost(totals, fmt, t)],
            [
              t(tokenFact("input", totals.coverage)),
              fmt.number(totals.tokens.input),
            ],
            [
              t(tokenFact("output", totals.coverage)),
              fmt.number(totals.tokens.output),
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
              totals.coverage.reported === totals.coverage.possible &&
                totals.coverage.estimated + totals.coverage.priced ===
                  totals.coverage.possible
                ? "overview.attempts"
                : "overview.summary",
              {
                count: totals.coverage.possible,
                calls: fmt.number(totals.coverage.possible),
                reported: fmt.number(totals.coverage.reported),
                priced: fmt.number(
                  totals.coverage.estimated + totals.coverage.priced,
                ),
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
                  [t("fact.knownSubtotal"), bucketCost(totals, fmt, t)],
                  ...FIELDS.map(
                    (key) =>
                      [
                        t(tokenFact(key, totals.coverage)),
                        fmt.number(totals.tokens[key]),
                      ] as const,
                  ),
                  [t("fact.attempts"), fmt.number(totals.coverage.possible)],
                  [
                    t("fact.usageRecorded"),
                    `${fmt.number(totals.coverage.reported)}/${fmt.number(totals.coverage.possible)}`,
                  ],
                  [
                    t("fact.pricedAttempts"),
                    `${fmt.number(totals.coverage.estimated + totals.coverage.priced)}/${fmt.number(totals.coverage.possible)}`,
                  ],
                  [
                    t("fact.inProgress"),
                    fmt.number(
                      totals.coverage.possible -
                        totals.coverage.settled -
                        totals.coverage.failed -
                        totals.coverage.unknown,
                    ),
                  ],
                  [
                    t("fact.outcomeUnknown"),
                    fmt.number(totals.coverage.unknown),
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
        <div id="empty" hidden={totals.coverage.possible !== 0}>
          <EmptyState
            icon={ChartColumn}
            size="compact"
            title={t("empty.title")}
          />
        </div>
        {totals.coverage.possible !== 0 && matching.length > 0 && (
          <RecordGroup variant="list" aria-label={t("breakdown.group")}>
            {matching.map(
              ({ bucket, key, title, provider, estimate: bucketEstimate }) => (
                <ListRow key={key}>
                  <RecordHeading
                    title={title}
                    actions={
                      <MetricValue>{bucketCost(bucket, fmt, t)}</MetricValue>
                    }
                    description={
                      <RecordMeta>
                        {provider && <span>{provider}</span>}
                        <span>
                          {t("bucket.attempts", {
                            count: bucket.coverage.possible,
                            calls: fmt.number(bucket.coverage.possible),
                          })}
                        </span>
                        {bucket.coverage.reported > 0 && (
                          <>
                            <span>
                              {t(
                                tokensExact(bucket.coverage)
                                  ? "bucket.input"
                                  : "bucket.knownInput",
                                {
                                  count: Number(bucket.tokens.input ?? 0),
                                  tokens: fmt.number(bucket.tokens.input ?? 0),
                                },
                              )}
                            </span>
                            <span>
                              {t(
                                tokensExact(bucket.coverage)
                                  ? "bucket.output"
                                  : "bucket.knownOutput",
                                {
                                  count: Number(bucket.tokens.output ?? 0),
                                  tokens: fmt.number(bucket.tokens.output ?? 0),
                                },
                              )}
                            </span>
                          </>
                        )}
                      </RecordMeta>
                    }
                  />
                  {compareSpend &&
                    bucketEstimate !== undefined &&
                    estimate !== undefined &&
                    estimate > 0 && (
                      <ShareBar value={bucketEstimate} total={estimate} />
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
                            [t("fact.knownCost"), bucketCost(bucket, fmt, t)],
                            [
                              t("fact.usagePerAttempts"),
                              `${fmt.number(bucket.coverage.reported)}/${fmt.number(bucket.coverage.possible)}`,
                            ],
                            [
                              t("fact.pricedPerAttempts"),
                              `${fmt.number(bucket.coverage.estimated + bucket.coverage.priced)}/${fmt.number(bucket.coverage.possible)}`,
                            ],
                            ...FIELDS.map(
                              (key) =>
                                [
                                  t(tokenFact(key, bucket.coverage)),
                                  fmt.number(bucket.tokens[key]),
                                ] as const,
                            ),
                          ]}
                        />
                      </Disclosure.Body>
                    </Disclosure.Content>
                  </Disclosure>
                </ListRow>
              ),
            )}
          </RecordGroup>
        )}
        {totals.coverage.possible !== 0 && matching.length === 0 && (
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
  { value: "all", days: 0 },
  { value: "30", days: 30 },
  { value: "7", days: 7 },
] as const;
type Period = (typeof PERIODS)[number];
type Read = {
  loading: boolean;
  accepted?: { report: Report; period: Period; group: Grouping };
  error?: { cause: unknown };
};

export function Usage({ context, locale }: PluginComponentProps) {
  const { runtime, track, signal: componentSignal } = context;
  const t = useTranslator(CATALOGS, locale);
  const fmt = useMemo(() => makeFormatters(locale, t), [locale, t]);
  const [group, setGroup] = useState<Grouping>("byProvider");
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
      const report = await track(async () => {
        const query = {
          groupBy: dimensions[group],
          ...(period.days
            ? {
                from: new Date(
                  Date.now() - period.days * 86400000,
                ).toISOString(),
              }
            : {}),
        };
        const pages = runtime.usage.report(query, signal);
        const { next, ...report } = await pages;
        return {
          ...report,
          items: next ? await pages.autoPagingToArray() : report.items,
        };
      });
      if (!signal.aborted)
        setRead({ loading: false, accepted: { report, period, group } });
    } catch (error) {
      if (!signal.aborted)
        setRead((previous) => ({
          ...previous,
          loading: false,
          error: { cause: error },
        }));
    }
  }, [runtime, track, componentSignal, period, group]);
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
            group={read.accepted.group}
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
                  onValueChange={(value) =>
                    value !== null && setGroup(value as Grouping)
                  }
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
