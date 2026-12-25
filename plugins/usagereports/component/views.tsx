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
  RecordButton,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Stats,
  Table,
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
        <RecordButton
          key={report.id}
          onClick={(event) => onOpen(report, event.currentTarget)}
        >
          <RecordSummary
            title={nameOf(report)}
            status={
              <RecordMeta>{t(`period.${report.period}.label`)}</RecordMeta>
            }
          />
        </RecordButton>
      ))}
    </RecordGroup>
  );
}

export function RemovalDialog({
  report,
  nameOf,
  feedback,
  archive: { busy, running, checking, cancelRemoval },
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
      isPending={running !== undefined && !checking}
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
                    ...usageFacts(totals, t, fmt),
                    [t("fact.lowerBoundUtc"), header.since],
                    [t("fact.observedAt"), header.observedAt],
                    [t("fact.reportId"), header.id],
                  ]}
                />
              </Disclosure.Body>
            </Disclosure.Content>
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
  const spent = ({ cost }: Usage) => Number(cost?.amount ?? 0);
  const highest = Math.max(...items.map(spent));
  return (
    <Table label={t("report.breakdown.title")}>
      <Table.Header>
        <Table.Column isRowHeader>{t("column.day", { zone })}</Table.Column>
        <Table.Column numeric>{t("column.cost")}</Table.Column>
        <Table.Column numeric>{t("fact.tokens.inputTokens")}</Table.Column>
        <Table.Column numeric>{t("fact.tokens.outputTokens")}</Table.Column>
      </Table.Header>
      <Table.Body>
        {items.map((bucket) => (
          <Table.Row
            key={bucket.day}
            details={<Facts values={usageFacts(bucket, t, fmt)} />}
          >
            <Table.RowHeader
              bar={highest > 0 ? spent(bucket) / highest : undefined}
            >
              {fmt.day(bucket.day!)}
            </Table.RowHeader>
            <Table.Cell numeric>{fmt.money(bucket.cost)}</Table.Cell>
            <Table.Cell numeric>{fmt.count(bucket.tokens?.input)}</Table.Cell>
            <Table.Cell numeric>{fmt.count(bucket.tokens?.output)}</Table.Cell>
          </Table.Row>
        ))}
      </Table.Body>
    </Table>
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
