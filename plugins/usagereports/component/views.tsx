import { type Ref } from "react";
import { Refresh, ChevronLeft } from "@flame/icons/react";
import { type Translate } from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  EmptyState,
  Facts,
  ListRow,
  Metadata,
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
  ListBox,
  Tooltip,
  Icon,
  AlertDialog,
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
        {titleFor(opened.record)}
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
        <Select
          value={period}
          onValueChange={(value) => catalog.choosePeriod(value as Period)}
          items={PERIODS.map((value) => ({
            value,
            label: t("period.windowed", {
              label: t(`period.${value}.label`),
              window: t(`period.${value}.window`),
            }),
          }))}
        >
          <Select.Trigger aria-label={t("capture.period.label")}>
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
  archive: { t, fmt, busy, locked, action, refs, removal },
  titleFor,
}: {
  archive: ReportArchive;
  titleFor: ReportTitleFor;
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
                {t("removal.title", {
                  title: titleFor(removing),
                })}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>
                {t("removal.description")}
              </AlertDialog.Description>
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
        {opened.loading && (
          <Metadata role="status">{t("report.reading")}</Metadata>
        )}
        {opened.error && (
          <Metadata role="alert">
            {t(summary ? "report.error.refresh" : "report.error.read", {
              error: opened.error,
            })}
          </Metadata>
        )}
        {summary ? (
          <ReportTotals
            summary={summary}
            capturedScope={capturedScope}
            t={t}
            fmt={fmt}
          />
        ) : (
          <Facts values={capturedScope} />
        )}
        {summary && summary.items.length > 0 && (
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                {t("report.breakdown.title")}
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <RecordGroup variant="list">
                  {summary.items.map((day) => (
                    <ListRow key={day.day}>
                      <RecordHeading
                        title={day.day}
                        description={t("report.breakdown.row", {
                          // Selects the plural form only; the exact JSONNumber is displayed.
                          count: Number(day.coverage.possible.toString()),
                          attempts: fmt.count(day.coverage.possible),
                          cost: fmt.amount(
                            day.estimated.find((m) => m.currency === "USD")
                              ?.amount,
                          ),
                        })}
                      />
                    </ListRow>
                  ))}
                </RecordGroup>
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        )}
      </PanelSection>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("report.identity.title")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Facts
              values={[
                [t("fact.reportId"), record.id],
                [t("fact.observedAt"), record.observedAt],
                [t("fact.lowerBoundUtc"), record.since],
              ]}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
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
  const { coverage, tokens, estimated, cost } = summary.totals;
  const estimate = estimated.find((m) => m.currency === "USD")?.amount;
  const charged = cost.find((m) => m.currency === "USD")?.amount;
  const fullUsage =
    String(coverage.missing) === "0" && String(coverage.reported) !== "0";
  const fullPricing = String(coverage.unpriced) === "0";
  const calls = fmt.count(coverage.possible);
  const reported = fmt.count(coverage.reported);
  const priced = fmt.count(
    BigInt(String(coverage.priced)) + BigInt(String(coverage.estimated)),
  );
  return (
    <>
      <Stats
        aria-label={t("totals.label")}
        values={[
          charged === undefined
            ? [t("fact.knownSubtotal"), fmt.amount(estimate)]
            : [t("fact.totalCost"), fmt.amount(charged)],
          [
            t(fullUsage ? "fact.tokens.inputTokens" : "fact.known.inputTokens"),
            fmt.count(tokens.input),
          ],
          [
            t(
              fullUsage
                ? "fact.tokens.outputTokens"
                : "fact.known.outputTokens",
            ),
            fmt.count(tokens.output),
          ],
        ]}
      />
      <Metadata>
        {t(
          fullUsage && fullPricing ? "overview.attempts" : "overview.summary",
          {
            count: Number(String(coverage.possible)),
            calls,
            reported,
            priced,
          },
        )}
      </Metadata>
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
                ...capturedScope,
                [t("fact.knownSubtotal"), fmt.amount(estimate)],
                [t("fact.totalCost"), fmt.amount(charged)],
                [t("fact.attempts"), calls],
                [t("fact.usageRecorded"), `${reported}/${calls}`],
                [t("fact.pricedAttempts"), `${priced}/${calls}`],
                [t("fact.outcomeUnknown"), fmt.count(coverage.unknown)],
              ]}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </>
  );
}

export function ArchiveCatalog({
  archive,
  t,
  titleFor,
  onOpen,
}: {
  archive: ArchiveRead;
  t: Translate;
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
              <RecordSummary title={titleFor(header, "row.title")} />
            </RecordButton>
          ))}
        </RecordGroup>
      )}
    </PanelSection>
  );
}
