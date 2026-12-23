import { type Ref } from "react";
import { Refresh, ChevronLeft } from "@flame/icons/react";
import { type Translate } from "@flame/component-sdk";
import {
  AlertDialog,
  Button,
  Disclosure,
  EmptyState,
  Facts,
  Hang,
  Icon,
  Metadata,
  PanelTitle,
  RecordButton,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  SegmentedControl,
  Stats,
  Table,
  Toolbar,
  Tooltip,
} from "@flame/ui";
import { LIMITS } from "../contracts/limits";
import {
  PERIODS,
  type ArchiveRead,
  type Bucket,
  type Formatters,
  type Header,
  type OpenedReport,
  type Report,
  type ReportNames,
} from "./model";
import { type ReportArchive } from "./useReportArchive";

export function ArchiveControls({
  archive: { t, locked, action, refs, catalog, report },
}: {
  archive: ReportArchive;
}) {
  const opened = report.opened;
  const archive = catalog.read;
  const period = catalog.period;
  const { heading, refreshButton, saveButton, backButton } = refs;
  return opened ? (
    <Toolbar label={t("report.scope.label")}>
      <Tooltip>
        <Button
          ref={backButton}
          aria-label={t("report.back")}
          onClick={report.back}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={ChevronLeft} size="sm" />
        </Button>
        <Tooltip.Content>{t("report.back")}</Tooltip.Content>
      </Tooltip>
      <PanelTitle
        ref={heading}
        tabIndex={-1}
        size="sm"
        aria-level={2}
        style={{ flexBasis: 0 }}
      >
        {t(`report.${opened.record.period}`)}
      </PanelTitle>
      <Tooltip>
        <Button
          aria-label={t("report.refresh")}
          onClick={() => report.refresh(opened.record.id)}
          variant="ghost"
          isIconOnly
          isPending={opened.loading}
          size="md"
        >
          <Icon glyph={Refresh} size="md" />
        </Button>
        <Tooltip.Content>{t("report.refresh")}</Tooltip.Content>
      </Tooltip>
    </Toolbar>
  ) : (
    <Toolbar
      label={t("archive.actions.label")}
      actions={
        <Tooltip>
          <Button
            ref={refreshButton}
            aria-label={t("archive.refresh")}
            onClick={catalog.refresh}
            variant="ghost"
            isIconOnly
            isPending={archive.loading}
            size="md"
          >
            <Icon glyph={Refresh} size="md" />
          </Button>
          <Tooltip.Content>{t("archive.refresh")}</Tooltip.Content>
        </Tooltip>
      }
    >
      <Hang>
        <SegmentedControl
          aria-label={t("capture.period.label")}
          value={period}
          onValueChange={catalog.choosePeriod}
        >
          {PERIODS.map((value) => (
            <SegmentedControl.Item key={value} value={value}>
              {t(`period.${value}.window`)}
            </SegmentedControl.Item>
          ))}
        </SegmentedControl>
      </Hang>
      <Button
        ref={saveButton}
        disabled={locked}
        focusableWhenDisabled
        aria-busy={action?.kind === "capture"}
        onClick={catalog.save}
        variant="primary"
        isPending={action?.kind === "capture"}
      >
        {action?.kind === "capture" ? t("capture.saving") : t("capture.save")}
      </Button>
    </Toolbar>
  );
}

export function PendingCommands({
  archive: { t, busy, action, recovery },
}: {
  archive: ReportArchive;
}) {
  return recovery.commands.map((command) => {
    const key = command.idempotencyKey;
    const checking = action?.kind === "check" && action.key === key;
    const retiring = action?.kind === "retire" && action.key === key;
    return (
      <Toolbar key={key} label={t("pending.label")}>
        <Metadata>{t("pending.note")}</Metadata>
        <Button
          disabled={busy}
          aria-busy={checking}
          onClick={() => recovery.check(command)}
          variant="ghost"
          isPending={checking}
        >
          {checking ? t("pending.checking") : t("pending.check")}
        </Button>
        <Button
          disabled={busy}
          aria-busy={retiring}
          onClick={() => recovery.retire(command)}
          variant="ghost"
          isPending={retiring}
        >
          {retiring ? t("pending.retiring") : t("pending.retire")}
        </Button>
      </Toolbar>
    );
  });
}

export function RemovalDialog({
  archive: { t, busy, locked, action, refs, removal },
  names,
}: {
  archive: ReportArchive;
  names: ReportNames;
}) {
  const removing = removal.target;
  if (!removing) return null;
  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open) removal.dismiss();
      }}
    >
      <AlertDialog.Backdrop
        isDismissable={!busy}
        isKeyboardDismissDisabled={!!busy}
      >
        <AlertDialog.Container
          size="sm"
          initialFocus={refs.cancelRemoval}
          finalFocus={removal.focusReturn}
        >
          <AlertDialog.Dialog>
            <AlertDialog.CloseTrigger
              aria-label={t("removal.close")}
              disabled={!!busy}
            />
            <AlertDialog.Header>
              <AlertDialog.Icon status="danger" />
              <AlertDialog.Heading>
                {t("removal.title", { title: names.title(removing) })}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>
                {t("removal.description")}
              </AlertDialog.Description>
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={refs.cancelRemoval}
                variant="tertiary"
                disabled={busy}
                onClick={removal.dismiss}
              >
                {t("removal.cancel")}
              </Button>
              <Button
                disabled={locked}
                aria-busy={action?.kind === "removal"}
                onClick={removal.confirm}
                variant="danger"
                isPending={action?.kind === "removal"}
              >
                {action?.kind === "removal"
                  ? t("removal.removing")
                  : t("report.remove")}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}

export function SavedReport({
  opened,
  names,
  removeButton,
  pending,
  remove,
  t,
  fmt,
}: {
  opened: OpenedReport;
  names: ReportNames;
  removeButton: Ref<HTMLButtonElement>;
  pending: boolean;
  remove: () => void;
  t: Translate;
  fmt: Formatters;
}) {
  const { record } = opened;
  const summary = "summary" in record ? record.summary : undefined;
  return (
    <>
      {opened.loading && (
        <Metadata role="status" className={summary && "sr-only"}>
          {t("report.reading")}
        </Metadata>
      )}
      {opened.error && (
        <Metadata role="alert">
          {t(summary ? "report.error.refresh" : "report.error.read", {
            error: opened.error,
          })}
        </Metadata>
      )}
      {summary && (
        <>
          <RecordGroup aria-label={t("totals.label")}>
            <RecordMeta>
              <span>{names.range(record)}</span>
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
                    [t("fact.lowerBoundUtc"), record.since],
                    [t("fact.observedAt"), record.observedAt],
                    [t("fact.reportId"), record.id],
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
          disabled={pending}
          onClick={remove}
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

export function ArchiveCatalog({
  archive,
  t,
  names,
  onOpen,
}: {
  archive: ArchiveRead;
  t: Translate;
  names: ReportNames;
  onOpen(header: Header, opener: HTMLElement): void;
}) {
  const headers = archive.accepted;
  return (
    <RecordGroup>
      {archive.loading && !headers && (
        <Metadata role="status">{t("archive.reading")}</Metadata>
      )}
      {archive.error && (
        <Metadata role="alert">
          {t(headers ? "archive.error.retained" : "archive.error", {
            error: archive.error,
          })}
        </Metadata>
      )}
      {headers && !headers.length && (
        <EmptyState title={t("archive.empty.title")} />
      )}
      {headers && headers.length > 0 && (
        <>
          <Metadata>
            {t("archive.count", {
              count: headers.length,
              capacity: LIMITS.maxReports,
            })}
          </Metadata>
          <RecordGroup variant="list" aria-label={t("archive.list.label")}>
            {headers.map((header) => (
              <RecordButton
                key={header.id}
                onClick={(event) => onOpen(header, event.currentTarget)}
              >
                <RecordSummary
                  title={names.range(header)}
                  status={
                    <RecordMeta>
                      {t(`period.${header.period}.label`)}
                    </RecordMeta>
                  }
                />
              </RecordButton>
            ))}
          </RecordGroup>
        </>
      )}
    </RecordGroup>
  );
}
