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
  PanelSection,
  Select,
  SegmentedControl,
  Toolbar,
  SkeletonList,
} from "@flame/ui";
import { Breakdown, usageFacts } from "./breakdown";
import { makeFormatters, measured, MEASURES } from "./figures";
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
  GROUPS,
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
    { subject: period },
  );
  const breakdown = useRuntimeSnapshot(
    context,
    TOPICS,
    (signal) => readSources(context, period, group, day, signal),
    { subject: [period, group, day].join(" ") },
  );
  const days = daily.value;
  const sources = breakdown.value;
  const error = daily.error ?? breakdown.error;
  const reported = MEASURES.filter(
    (field) => days && measured(days.totals, field) !== undefined,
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
              options={PERIODS.map((value) => ({
                value,
                label: t(`period.${value}`),
              }))}
            />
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
          title={t(days ? `status.stale.${period}` : "read.failed")}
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
      {days && days.totals.calls === 0 && (
        <EmptyState icon={ChartColumn} title={t("empty.title")} />
      )}
      {days && days.totals.calls > 0 && (
        <>
          <Overview
            days={days}
            measure={measure}
            onMeasureChange={setMeasure}
            day={day}
            onDayChange={setDay}
            t={t}
            fmt={fmt}
            locale={locale}
          />
          <PanelSection
            title={t("breakdown.title")}
            actions={
              <Select
                aria-label={t("group.label")}
                variant="secondary"
                value={group}
                onValueChange={setGroup}
                options={GROUPS.map((value) => ({
                  value,
                  label: t(`group.${value}`),
                }))}
              />
            }
          >
            {sources ? (
              <Breakdown
                sources={sources}
                measure={measure}
                group={group}
                t={t}
                fmt={fmt}
                locale={locale}
              />
            ) : (
              breakdown.loading && <SkeletonList label={t("common.loading")} />
            )}
          </PanelSection>
          {sources && <Accounting sources={sources} t={t} fmt={fmt} />}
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
  const { calls, completed, failed, unknown } = report.totals;
  return (
    <Disclosure summary={t("accounting.title")}>
      <Facts
        values={[
          ...usageFacts(report.totals, t, fmt),
          [
            t("fact.inProgress"),
            fmt.count(calls - completed - failed - unknown),
          ],
          [t("fact.outcomeUnknown"), fmt.count(unknown)],
          [t("fact.sessions"), fmt.count(report.sessions)],
          [t("fact.runs"), fmt.count(report.runs)],
          [t("fact.observedAt"), fmt.observedAt(report.observedAt)],
        ]}
      />
      <Metadata>{t("accounting.note")}</Metadata>
    </Disclosure>
  );
}
