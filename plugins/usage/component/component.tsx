import { useMemo, useState } from "react";
import {
  failureText,
  type PluginComponentProps,
  useRuntimeSnapshot,
  useTranslator,
} from "@flame/component-sdk";
import { ChartColumn } from "@flame/icons/react";
import {
  Disclosure,
  EmptyState,
  Facts,
  Hang,
  Metadata,
  Notice,
  Panel,
  PanelHeader,
  SegmentedControl,
  Toolbar,
  SkeletonList,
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
  type Grouping,
  type Period,
} from "./reports";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const TOPICS = [{ name: "usage" }] as const;

export function Usage({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const fmt = useMemo(() => makeFormatters(locale), [locale]);
  const [period, setPeriod] = useState<Period>("all");
  const [day, setDay] = useState<string>();
  const [group, setGroup] = useState<Grouping>("byModel");
  const [chosen, setMeasure] = useState<Measure>();
  const daily = useRuntimeSnapshot(
    context,
    TOPICS,
    (signal) => readDays(context, period, signal),
    period,
  );
  const breakdown = useRuntimeSnapshot(
    context,
    TOPICS,
    (signal) => readSources(context, period, group, day, signal),
    [period, group, day].join(" "),
  );
  const days = daily.value;
  const sources = breakdown.value;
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
        <Toolbar label={t("scope.label")}>
          <Hang>
            <SegmentedControl
              aria-label={t("period.label")}
              value={period}
              onValueChange={(next) => {
                setDay(undefined);
                setPeriod(next);
              }}
            >
              {PERIODS.map((value) => (
                <SegmentedControl.Item key={value} value={value}>
                  {t(`period.${value}`)}
                </SegmentedControl.Item>
              ))}
            </SegmentedControl>
          </Hang>
        </Toolbar>
      }
    >
      {!days && error === undefined && (
        <SkeletonList label={t("common.loading")} />
      )}
      {error !== undefined && (
        <Notice
          status="danger"
          title={t(days ? `status.stale.${days.period}` : "read.failed")}
          action={{
            label: t("common.retry"),
            onClick: () => {
              daily.reload();
              breakdown.reload();
            },
            isPending: daily.loading || breakdown.loading,
          }}
        >
          {failureText(error, t)}
        </Notice>
      )}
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
