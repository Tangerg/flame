import { useRef, type ReactNode, type Ref, type RefObject } from "react";
import { useRuntimeSnapshot, type Translate } from "@flame/component-sdk";
import {
  AlertDialog,
  Button,
  Disclosure,
  Facts,
  Notice,
  RecordButton,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Stats,
  Table,
  Toolbar,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import type {
  BoundContext,
  Bucket,
  Formatters,
  Header,
  Report,
  ReportName,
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
  opener,
  onConfirm,
  t,
}: {
  report: Header;
  nameOf: ReportName;
  feedback: ReactNode;
  archive: ReportArchive;
  opener: RefObject<HTMLElement | null>;
  onConfirm(): void;
  t: Translate;
}) {
  const cancelButton = useRef<HTMLButtonElement>(null);
  const locked = running !== undefined;
  return (
    <AlertDialog open onOpenChange={(open) => !open && cancelRemoval()}>
      <AlertDialog.Backdrop
        isDismissable={!locked}
        isKeyboardDismissDisabled={locked}
      >
        <AlertDialog.Container
          size="sm"
          initialFocus={cancelButton}
          finalFocus={opener}
        >
          <AlertDialog.Dialog>
            <AlertDialog.CloseTrigger
              aria-label={t("common.close")}
              disabled={locked}
            />
            <AlertDialog.Header>
              <AlertDialog.Icon status="danger" />
              <AlertDialog.Heading>
                {t(`removal.title.${report.period}`)}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>
                {t("removal.description", { range: nameOf(report) })}
              </AlertDialog.Description>
              {feedback}
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={cancelButton}
                variant="tertiary"
                disabled={locked}
                onClick={cancelRemoval}
              >
                {t("common.cancel")}
              </Button>
              <Button
                variant="danger"
                disabled={busy}
                isPending={locked && !checking}
                onClick={onConfirm}
              >
                {t("common.delete")}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}

export function SavedReport({
  context,
  operations,
  header,
  name,
  removeButton,
  busy,
  onRemove,
  t,
  fmt,
}: {
  context: BoundContext;
  operations: ReportArchive["operations"];
  header: Header;
  name: string;
  removeButton: Ref<HTMLButtonElement>;
  busy: boolean;
  onRemove(): void;
  t: Translate;
  fmt: Formatters;
}) {
  // A saved report never changes, so there is nothing to follow.
  const { value, error, loading, reload } = useRuntimeSnapshot(
    context,
    [],
    (signal) => operations.query(METHODS.get, { id: header.id }, signal),
  );
  const summary = value?.summary;
  return (
    <>
      {error ? (
        <Notice
          status="danger"
          title={t("report.failed")}
          action={{
            label: t("common.retry"),
            onClick: reload,
            isPending: loading,
          }}
        >
          {error}
        </Notice>
      ) : (
        !summary && <p role="status">{t("common.loading")}</p>
      )}
      {summary && (
        <>
          <RecordGroup aria-label={t("totals.label")}>
            <RecordMeta>
              <span>{name}</span>
              <Coverage bucket={summary.totals} t={t} fmt={fmt} />
            </RecordMeta>
            <Stats
              values={[
                [
                  t(
                    summary.totals.cost.length
                      ? "column.cost"
                      : "fact.estimatedCost",
                  ),
                  fmt.money([
                    ...summary.totals.cost,
                    ...summary.totals.estimated,
                  ]),
                ],
                [
                  t("fact.tokens.inputTokens"),
                  fmt.count(summary.totals.tokens.input),
                ],
                [
                  t("fact.tokens.outputTokens"),
                  fmt.count(summary.totals.tokens.output),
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
                    ...bucketFacts(summary.totals, t, fmt),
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
      <Toolbar label={t("report.actions.label")}>
        <Button
          ref={removeButton}
          disabled={busy}
          focusableWhenDisabled
          onClick={onRemove}
          variant="danger-soft"
        >
          {t("report.remove")}
        </Button>
      </Toolbar>
    </>
  );
}

function priced({ coverage }: Bucket) {
  return BigInt(`${coverage.priced}`) + BigInt(`${coverage.estimated}`);
}

function Coverage({
  bucket,
  t,
  fmt,
}: {
  bucket: Bucket;
  t: Translate;
  fmt: Formatters;
}) {
  const { possible, missing, unpriced } = bucket.coverage;
  return (
    <span>
      {t(
        `${missing}` === "0" && `${unpriced}` === "0"
          ? "overview.attempts"
          : "overview.summary",
        {
          // Selects the plural form only; the exact JSONNumber is displayed.
          count: Number(`${possible}`),
          calls: fmt.count(possible),
          reported: fmt.count(bucket.coverage.reported),
          priced: fmt.count(`${priced(bucket)}`),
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
  const spent = ({ cost, estimated }: Bucket) =>
    [...cost, ...estimated].reduce(
      (total, { amount }) => total + Number(amount),
      0,
    );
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
            details={<Facts values={bucketFacts(bucket, t, fmt)} />}
          >
            <Table.RowHeader
              bar={highest > 0 ? spent(bucket) / highest : undefined}
            >
              {fmt.day(bucket.day!)}
            </Table.RowHeader>
            <Table.Cell numeric>
              {fmt.money([...bucket.cost, ...bucket.estimated])}
            </Table.Cell>
            <Table.Cell numeric>{fmt.count(bucket.tokens.input)}</Table.Cell>
            <Table.Cell numeric>{fmt.count(bucket.tokens.output)}</Table.Cell>
          </Table.Row>
        ))}
      </Table.Body>
    </Table>
  );
}

/** What a bucket recorded, to the last digit. */
function bucketFacts(bucket: Bucket, t: Translate, fmt: Formatters) {
  const { coverage, tokens, cost, estimated } = bucket;
  const calls = fmt.count(coverage.possible);
  return [
    [t("fact.estimatedCost"), fmt.exactMoney(estimated)],
    [t("fact.billedCost"), fmt.exactMoney(cost)],
    [t("fact.tokens.inputTokens"), fmt.count(tokens.input)],
    [t("fact.tokens.outputTokens"), fmt.count(tokens.output)],
    [t("fact.attempts"), calls],
    [t("fact.usageRecorded"), `${fmt.count(coverage.reported)}/${calls}`],
    [t("fact.pricedAttempts"), `${fmt.count(`${priced(bucket)}`)}/${calls}`],
    [t("fact.outcomeUnknown"), fmt.count(coverage.unknown)],
  ] as const;
}
