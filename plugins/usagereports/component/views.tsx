import { type Ref } from "react";
import { Refresh } from "@flame/icons/react";
import { type Translate } from "@flame/component-sdk";
import {
  BackButton,
  Button,
  Disclosure,
  EmptyState,
  Facts,
  IconButton,
  ListRow,
  Metadata,
  ModalDialog,
  PanelSection,
  PanelTitle,
  RecordButton,
  RecordGroup,
  RecordHeading,
  RecordSummary,
  Hang,
  Select,
  Stats,
  Toolbar,
} from "@flame/ui";
import { LIMITS } from "../contracts/limits";
import {
  PERIODS,
  lowerBound,
  observed,
  type ArchiveRead,
  type Formatters,
  type Header,
  type OpenedReport,
  type Period,
  type Report,
  type ReportTitleFor,
} from "./model";
import { type ReportArchive } from "./useReportArchive";

export function ArchiveControls({
  archive: { t, locked, action, refs, catalog, report },
  titleFor,
}: {
  archive: ReportArchive;
  titleFor: ReportTitleFor;
}) {
  const opened = report.opened;
  const archive = catalog.read;
  const period = catalog.period;
  const { heading, refreshButton, saveButton, backButton } = refs;
  return opened ? (
    <Toolbar label={t("report.scope.label")}>
      <BackButton ref={backButton} aria-label={t("report.back")} onClick={report.back} />
      <PanelTitle
        ref={heading}
        tabIndex={-1}
        size="sm"
        aria-level={2}
        style={{ flexBasis: 0 }}
      >
        {titleFor(opened.record)}
      </PanelTitle>
      <IconButton
        icon={Refresh}
        aria-label={t("report.refresh")}
        size="md"
        pending={opened.loading}
        onClick={() => report.refresh(opened.record.id)}
      />
    </Toolbar>
  ) : (
    <Toolbar
      label={t("archive.actions.label")}
      actions={
        <IconButton
          ref={refreshButton}
          icon={Refresh}
          aria-label={t("archive.refresh")}
          size="md"
          pending={archive.loading}
          onClick={catalog.refresh}
        />
      }
    >
      <Hang>
        <Select
          label={t("capture.period.label")}
          value={period}
          onValueChange={(value) => catalog.choosePeriod(value as Period)}
          options={PERIODS.map((value) => ({
            value,
            label: t("period.windowed", {
              label: t(`period.${value}.label`),
              window: t(`period.${value}.window`),
            }),
          }))}
        />
      </Hang>
      <Button
        ref={saveButton}
        variant="primary"
        disabled={locked}
        focusableWhenDisabled
        pending={action?.kind === "capture"}
        aria-busy={action?.kind === "capture"}
        onClick={catalog.save}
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
          pending={checking}
          aria-busy={checking}
          onClick={() => recovery.check(command)}
        >
          {checking ? t("pending.checking") : t("pending.check")}
        </Button>
        <Button
          disabled={busy}
          pending={retiring}
          aria-busy={retiring}
          onClick={() => recovery.retire(command)}
        >
          {retiring ? t("pending.retiring") : t("pending.retire")}
        </Button>
      </Toolbar>
    );
  });
}

export function RemovalDialog({
  archive: { t, fmt, busy, locked, action, refs, removal },
  titleFor,
}: {
  archive: ReportArchive;
  titleFor: ReportTitleFor;
}) {
  const removing = removal.target;
  if (!removing) return null;
  return (
    <ModalDialog
      open
      role="alertdialog"
      title={t("removal.title", {
        title: titleFor(removing),
      })}
      description={t("removal.description")}
      closeLabel={t("removal.close")}
      size="sm"
      initialFocus={refs.cancelRemoval}
      finalFocus={removal.focusReturn}
      dismissible={!busy}
      onOpenChange={(open) => {
        if (!open) removal.dismiss();
      }}
      footer={
        <>
          <Button
            ref={refs.cancelRemoval}
            variant="ghost"
            disabled={busy}
            onClick={removal.dismiss}
          >
            {t("removal.cancel")}
          </Button>
          <Button
            variant="tonal"
            tone="negative"
            disabled={locked}
            pending={action?.kind === "removal"}
            aria-busy={action?.kind === "removal"}
            onClick={removal.confirm}
          >
            {action?.kind === "removal"
              ? t("removal.removing")
              : t("report.remove")}
          </Button>
        </>
      }
    >
      <Facts
        values={[
          [
            t("fact.period"),
            t("period.windowed", {
              label: t(`period.${removing.period}.label`),
              window: t(`period.${removing.period}.window`),
            }),
          ],
          [t("fact.observation"), observed(removing, fmt)],
          [t("fact.lowerBound"), lowerBound(removing, t, fmt)],
        ]}
      />
    </ModalDialog>
  );
}

export function SavedReport({
  opened,
  removeButton,
  pending,
  remove,
  t,
  fmt,
}: {
  opened: OpenedReport;
  removeButton: Ref<HTMLButtonElement>;
  pending: boolean;
  remove: () => void;
  t: Translate;
  fmt: Formatters;
}) {
  const { record } = opened;
  const summary = "summary" in record ? record.summary : undefined;
  const period = t("period.windowed", {
    label: t(`period.${record.period}.label`),
    window: t(`period.${record.period}.window`),
  });
  const capturedScope = [
    [t("fact.observation"), observed(record, fmt)],
    [t("fact.lowerBound"), lowerBound(record, t, fmt)],
  ] as const;
  return (
    <>
      <PanelSection title={t("overview.title")} description={period}>
        {opened.loading && <Metadata role="status">{t("report.reading")}</Metadata>}
        {opened.error && (
          <Metadata role="alert">
            {t(summary ? "report.error.refresh" : "report.error.read", { error: opened.error })}
          </Metadata>
        )}
        {summary ? (
          <ReportTotals summary={summary} capturedScope={capturedScope} t={t} fmt={fmt} />
        ) : (
          <Facts values={capturedScope} />
        )}
        {summary && summary.byDay.length > 0 && (
          <Disclosure title={t("report.breakdown.title")}>
            <RecordGroup variant="list">
              {summary.byDay.map((day) => (
                <ListRow key={day.key}>
                  <RecordHeading
                    title={day.key}
                    description={t("report.breakdown.row", {
                      // Selects the plural form only; the exact JSONNumber is displayed.
                      count: Number(day.coverage.calls.toString()),
                      attempts: fmt.count(day.coverage.calls),
                      cost: fmt.amount(day.recordedCostUsd),
                    })}
                  />
                </ListRow>
              ))}
            </RecordGroup>
          </Disclosure>
        )}
      </PanelSection>
      <Disclosure title={t("report.identity.title")}>
        <Facts
          values={[
            [t("fact.reportId"), record.id],
            [t("fact.observedAt"), record.observedAt],
            [t("fact.lowerBoundUtc"), record.since],
          ]}
        />
      </Disclosure>
      <Toolbar label={t("report.actions.label")}>
        <Button
          ref={removeButton}
          variant="tonal"
          tone="negative"
          disabled={pending}
          onClick={remove}
        >
          {t("report.remove")}
        </Button>
      </Toolbar>
    </>
  );
}

function ReportTotals({
  summary,
  capturedScope,
  t,
  fmt,
}: {
  summary: Report["summary"];
  capturedScope: readonly (readonly [string, string])[];
  t: Translate;
  fmt: Formatters;
}) {
  const { coverage, total } = summary;
  // ModelUsage omits zero fields. Coverage says whether the zero has evidence.
  const implicitTokens = String(coverage.reportedCalls) === "0" ? undefined : 0;
  const fullUsage = String(coverage.reportedCalls) === String(coverage.calls);
  const fullPricing = String(coverage.pricedCalls) === String(coverage.calls);
  const calls = fmt.count(coverage.calls);
  const reported = fmt.count(coverage.reportedCalls);
  const priced = fmt.count(coverage.pricedCalls);
  return (
    <>
      <Stats
        aria-label={t("totals.label")}
        values={[
          total.costUsd === undefined
            ? [t("fact.knownSubtotal"), fmt.amount(summary.recordedCostUsd)]
            : [t("fact.totalCost"), fmt.amount(total.costUsd)],
          [
            t(fullUsage ? "fact.tokens.inputTokens" : "fact.known.inputTokens"),
            fmt.count(total.inputTokens ?? implicitTokens),
          ],
          [
            t(fullUsage ? "fact.tokens.outputTokens" : "fact.known.outputTokens"),
            fmt.count(total.outputTokens ?? implicitTokens),
          ],
        ]}
      />
      <Metadata>
        {t(fullUsage && fullPricing ? "overview.attempts" : "overview.summary", {
          count: Number(String(coverage.calls)),
          calls,
          reported,
          priced,
        })}
      </Metadata>
      <Disclosure title={t("accounting.title")}>
        <Facts
          values={[
            ...capturedScope,
            [t("fact.knownSubtotal"), fmt.amount(summary.recordedCostUsd)],
            [t("fact.totalCost"), fmt.amount(total.costUsd)],
            [t("fact.attempts"), calls],
            [t("fact.usageRecorded"), `${reported}/${calls}`],
            [t("fact.pricedAttempts"), `${priced}/${calls}`],
            [t("fact.outcomeUnknown"), fmt.count(coverage.unknownCalls)],
          ]}
        />
      </Disclosure>
    </>
  );
}

export function ArchiveCatalog({
  archive,
  t,
  fmt,
  titleFor,
  onOpen,
}: {
  archive: ArchiveRead;
  t: Translate;
  fmt: Formatters;
  titleFor: ReportTitleFor;
  onOpen(header: Header, opener: HTMLElement): void;
}) {
  const headers = archive.accepted;
  return (
    <PanelSection
      title={t("archive.title")}
      description={
        headers &&
        t("archive.count", {
          count: headers.length,
          capacity: LIMITS.maxReports,
        })
      }
    >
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
        <RecordGroup variant="list" aria-label={t("archive.list.label")}>
          {headers.map((header) => (
            <RecordButton
              key={header.id}
              onClick={(event) => onOpen(header, event.currentTarget)}
            >
              <RecordSummary
                title={titleFor(header, "row.title")}
                description={t("row.description", {
                  since: lowerBound(header, t, fmt),
                })}
              />
            </RecordButton>
          ))}
        </RecordGroup>
      )}
    </PanelSection>
  );
}
