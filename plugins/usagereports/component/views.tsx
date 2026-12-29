import type { ReactNode } from "react";
import {
  SnapshotStatus,
  useRuntimeSnapshot,
  type Translate,
} from "@flame/component-sdk";
import {
  ConfirmDialog,
  type ConfirmDialogProps,
  Disclosure,
  Facts,
  RecordEntry,
  RecordGroup,
  RecordMeta,
  ReportTable,
  Stats,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import type {
  BoundContext,
  Formatters,
  Header,
  Report,
  ReportName,
  Usage,
} from "./model";
import type { ReportArchive } from "./useReportArchive";

export function SavedReports({
  reports,
  nameOf,
  onOpen,
  t,
}: {
  reports: readonly Header[];
  nameOf: ReportName;
  onOpen(report: Header, row: HTMLElement): void;
  t: Translate;
}) {
  return (
    <RecordGroup variant="list" aria-label={t("archive.list.label")}>
      {reports.map((report) => (
        <RecordEntry
          key={report.id}
          onOpen={(row) => onOpen(report, row)}
          title={nameOf(report)}
          status={<RecordMeta>{t(`period.${report.period}.label`)}</RecordMeta>}
        />
      ))}
    </RecordGroup>
  );
}

export function RemovalDialog({
  report,
  nameOf,
  feedback,
  archive: { busy, running, cancelRemoval },
  finalFocus,
  onConfirm,
  t,
}: {
  report: Header;
  nameOf: ReportName;
  feedback: ReactNode;
  archive: ReportArchive;
  finalFocus: ConfirmDialogProps["finalFocus"];
  onConfirm(): void;
  t: Translate;
}) {
  return (
    <ConfirmDialog
      open
      title={t(`removal.title.${report.period}`)}
      description={t("removal.description", { range: nameOf(report) })}
      confirmLabel={t("common.delete")}
      cancelLabel={t("common.cancel")}
      destructive
      isPending={running !== undefined}
      disabled={busy}
      finalFocus={finalFocus}
      onConfirm={onConfirm}
      onCancel={cancelRemoval}
    >
      {feedback}
    </ConfirmDialog>
  );
}

export function SavedReport({
  context,
  operations,
  header,
  name,
  t,
  fmt,
}: {
  context: BoundContext;
  operations: ReportArchive["operations"];
  header: Header;
  name: string;
  t: Translate;
  fmt: Formatters;
}) {
  // A saved report never changes, so there is nothing to follow.
  const reading = useRuntimeSnapshot(context, [], (signal) =>
    operations.query(METHODS.get, { id: header.id }, signal),
  );
  const summary = reading.value?.summary;
  const totals = summary?.totals;
  return (
    <>
      <SnapshotStatus snapshot={reading} failed={t("report.failed")} t={t} />
      {summary && totals && (
        <>
          <RecordGroup aria-label={t("totals.label")}>
            <RecordMeta>
              <span>{name}</span>
              <Calls usage={totals} t={t} fmt={fmt} />
            </RecordMeta>
            <Stats
              values={[
                [t("fact.estimatedCost"), fmt.money(totals.cost)],
                [t("fact.tokens.inputTokens"), fmt.count(totals.tokens?.input)],
                [
                  t("fact.tokens.outputTokens"),
                  fmt.count(totals.tokens?.output),
                ],
              ]}
            />
          </RecordGroup>
          {summary.items.length > 1 && (
            <Days summary={summary} t={t} fmt={fmt} />
          )}
          <Disclosure summary={t("accounting.title")}>
            <Facts
              values={[
                ...usageFacts(totals, t, fmt),
                [t("fact.lowerBoundUtc"), header.since],
                [t("fact.observedAt"), header.observedAt],
                [t("fact.reportId"), header.id],
              ]}
            />
          </Disclosure>
        </>
      )}
    </>
  );
}

function Calls({
  usage: { calls, reported, priced },
  t,
  fmt,
}: {
  usage: Usage;
  t: Translate;
  fmt: Formatters;
}) {
  return (
    <span>
      {t(
        [reported, priced].every((part) => `${part}` === `${calls}`)
          ? "overview.calls"
          : "overview.summary",
        {
          // Selects the plural form only; the exact JSONNumber is displayed.
          count: Number(`${calls}`),
          calls: fmt.count(calls),
          reported: fmt.count(reported),
          priced: fmt.count(priced),
        },
      )}
    </span>
  );
}

function Days({
  summary: { items, zone },
  t,
  fmt,
}: {
  summary: Report["summary"];
  t: Translate;
  fmt: Formatters;
}) {
  return (
    <ReportTable
      label={t("report.breakdown.title")}
      rows={items}
      rowKey={(bucket) => bucket.day!}
      name={{
        label: t("column.day", { zone }),
        render: (bucket) => fmt.day(bucket.day!),
      }}
      compare={{
        value: ({ cost }) => (cost ? Number(cost.amount) : undefined),
      }}
      columns={[
        {
          id: "cost",
          numeric: true,
          label: t("column.cost"),
          render: (bucket) => fmt.money(bucket.cost),
        },
        {
          id: "input",
          numeric: true,
          label: t("fact.tokens.inputTokens"),
          render: (bucket) => fmt.count(bucket.tokens?.input),
        },
        {
          id: "output",
          numeric: true,
          label: t("fact.tokens.outputTokens"),
          render: (bucket) => fmt.count(bucket.tokens?.output),
        },
      ]}
      details={(bucket) => <Facts values={usageFacts(bucket, t, fmt)} />}
    />
  );
}

/** What the calls recorded, to the last digit. */
function usageFacts(usage: Usage, t: Translate, fmt: Formatters) {
  const calls = fmt.count(usage.calls);
  return [
    [t("fact.estimatedCost"), fmt.exactMoney(usage.cost)],
    [t("fact.tokens.inputTokens"), fmt.count(usage.tokens?.input)],
    [t("fact.tokens.outputTokens"), fmt.count(usage.tokens?.output)],
    [t("fact.calls"), calls],
    [t("fact.usageRecorded"), `${fmt.count(usage.reported)}/${calls}`],
    [t("fact.pricedCalls"), `${fmt.count(usage.priced)}/${calls}`],
    [t("fact.outcomeUnknown"), fmt.count(usage.unknown)],
  ] as const;
}
