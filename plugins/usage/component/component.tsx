import { useCallback, useMemo, useState } from "react";
import {
  failureText,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import { ChartColumn, Refresh } from "@flame/icons/react";
import {
  Button,
  Disclosure,
  EmptyState,
  Facts,
  Hang,
  Icon,
  Metadata,
  Panel,
  PanelHeader,
  SegmentedControl,
  Toolbar,
  Tooltip,
} from "@flame/ui";
import { Breakdown, bucketFacts } from "./breakdown";
import { knownCost, makeFormatters, measured, MEASURES } from "./figures";
import type { Measure } from "./figures";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
import { Overview } from "./overview";
import {
  PERIODS,
  readDays,
  readSources,
  scopeOf,
  useRead,
  type Grouping,
} from "./reports";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function Usage({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const fmt = useMemo(() => makeFormatters(locale), [locale]);
  // A new object reads the same period again, up to now.
  const [scope, setScope] = useState(() => scopeOf("all"));
  const [day, setDay] = useState<string>();
  const [group, setGroup] = useState<Grouping>("byModel");
  const [chosen, setMeasure] = useState<Measure>();
  const daily = useRead(
    context,
    useCallback(
      (signal: AbortSignal) => readDays(context, scope, signal),
      [context, scope],
    ),
  );
  const breakdown = useRead(
    context,
    useCallback(
      (signal: AbortSignal) => readSources(context, scope, group, day, signal),
      [context, scope, group, day],
    ),
  );
  const days = daily.value;
  const sources = breakdown.value;
  const loading = daily.loading || breakdown.loading;
  const error = daily.error ?? breakdown.error;
  const [currency = "USD"] = days ? knownCost(days.totals).keys() : [];
  const reported = MEASURES.filter(
    (field) => days && measured(days.totals, field, currency) !== undefined,
  );
  const measure =
    chosen && reported.includes(chosen) ? chosen : (reported[0] ?? "cost");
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
                  onClick={() => setScope(scopeOf(scope.period))}
                  variant="ghost"
                  isIconOnly
                  isPending={loading}
                  size="md"
                >
                  <Icon glyph={Refresh} size="md" />
                </Button>
                <Tooltip.Content>{t("refresh")}</Tooltip.Content>
              </Tooltip>
            }
          >
            <Hang>
              <SegmentedControl
                aria-label={t("period.label")}
                value={scope.period}
                onValueChange={(period) => {
                  setDay(undefined);
                  setScope(scopeOf(period));
                }}
              >
                {PERIODS.map((period) => (
                  <SegmentedControl.Item key={period} value={period}>
                    {t(`period.${period}`)}
                  </SegmentedControl.Item>
                ))}
              </SegmentedControl>
            </Hang>
          </Toolbar>
          {error ? (
            <Metadata role="alert">
              {t("status.error", {
                error: failureText(error.cause, t("read.failed")),
              })}
              {days && <> {t(`status.stale.${days.scope.period}`)}</>}
            </Metadata>
          ) : (
            <Metadata role="status" className={days && "sr-only"}>
              {t(loading ? "status.reading" : "status.loaded")}
            </Metadata>
          )}
        </>
      }
    >
      {days && days.totals.coverage.possible === 0 && (
        <EmptyState icon={ChartColumn} title={t("empty.title")} />
      )}
      {days && days.totals.coverage.possible > 0 && (
        <Overview
          days={days}
          currency={currency}
          measure={measure}
          onMeasureChange={setMeasure}
          day={day}
          onDayChange={setDay}
          t={t}
          fmt={fmt}
          locale={locale}
        />
      )}
      {days && days.totals.coverage.possible > 0 && sources && (
        <>
          <Breakdown
            sources={sources}
            currency={currency}
            measure={measure}
            group={group}
            onGroupChange={setGroup}
            t={t}
            fmt={fmt}
            locale={locale}
          />
          <Accounting sources={sources} t={t} fmt={fmt} />
        </>
      )}
    </Panel>
  );
}

function Accounting({
  sources: { report },
  t,
  fmt,
}: Pick<Parameters<typeof Breakdown>[0], "sources" | "t" | "fmt">) {
  const { coverage } = report.totals;
  return (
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
              ...bucketFacts(report.totals, t, fmt),
              [
                t("fact.inProgress"),
                fmt.count(
                  coverage.possible -
                    coverage.settled -
                    coverage.failed -
                    coverage.unknown,
                ),
              ],
              [t("fact.outcomeUnknown"), fmt.count(coverage.unknown)],
              [t("fact.sessions"), fmt.count(report.sessions)],
              [t("fact.runs"), fmt.count(report.runs)],
              [t("fact.observedAt"), fmt.observedAt(report.observedAt)],
            ]}
          />
          <Metadata>{t("accounting.note")}</Metadata>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
