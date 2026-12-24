import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslator, type PluginComponentProps } from "@flame/component-sdk";
import { ChevronLeft } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  DialogPresence,
  EmptyState,
  Hang,
  Icon,
  isImeKey,
  Notice,
  Panel,
  PanelHeader,
  PanelTitle,
  SegmentedControl,
  Toolbar,
  Tooltip,
  vocab,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import {
  makeFormatters,
  PERIODS,
  reportNames,
  type BoundContext,
  type Header,
  type Period,
} from "./model";
import { RemovalDialog, SavedReport, SavedReports } from "./views";
import { useReportArchive } from "./useReportArchive";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function UsageReports({ context, locale }: PluginComponentProps) {
  const bound = useMemo(() => {
    if (!context.binding)
      throw new Error("Saved usage reports require their declared backend");
    return { ...context, binding: context.binding };
  }, [context]);
  const { installationId, release, contributionId } = bound.binding;
  return (
    <Archive
      key={`${installationId}/${release}/${contributionId}`}
      context={bound}
      locale={locale}
    />
  );
}

function Archive({
  context,
  locale,
}: {
  context: BoundContext;
  locale: string;
}) {
  const t = useTranslator(CATALOGS, locale);
  const fmt = useMemo(() => makeFormatters(locale, t), [locale, t]);
  const archive = useReportArchive(context, t);
  const { reading, opened, removing, problem, busy, running } = archive;
  const reports = reading.value;
  const [period, setPeriod] = useState<Period>("daily");
  const nameOf = reportNames([...(reports ?? []), opened, removing], fmt);
  const viewport = useRef<HTMLDivElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const saveButton = useRef<HTMLButtonElement>(null);
  const removeButton = useRef<HTMLButtonElement>(null);
  // Where the reader left the list for the opened report.
  const place = useRef<{ row: HTMLElement; scrollTop: number }>(undefined);
  function open(report: Header, row: HTMLElement) {
    place.current = { row, scrollTop: viewport.current?.scrollTop ?? 0 };
    archive.open(report);
  }
  const openedId = opened?.id;
  useLayoutEffect(() => {
    const left = place.current;
    if (!left || !viewport.current) return;
    if (openedId) {
      viewport.current.scrollTop = 0;
      heading.current?.focus();
      return;
    }
    place.current = undefined;
    viewport.current.scrollTop = left.scrollTop;
    (left.row.isConnected ? left.row : saveButton.current)?.focus();
  }, [openedId]);

  const feedback = archive.unanswered ? (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: () => void archive.check(),
        isPending: archive.checking,
      }}
    >
      {problem?.text}
    </Notice>
  ) : (
    problem && (
      <Notice status="danger" title={problem.title}>
        {problem.text}
      </Notice>
    )
  );
  const saving = running === METHODS.capture;

  return (
    <Panel
      label={t("panel.title")}
      bodyViewportRef={viewport}
      onKeyDown={(event) => {
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          !opened ||
          removing ||
          !event.currentTarget.contains(event.target as Node)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        if (!event.repeat) archive.close();
      }}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
        opened ? (
          <Toolbar label={t("report.scope.label")}>
            <Tooltip.Button
              aria-label={t("report.back")}
              onClick={archive.close}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={ChevronLeft} size="sm" />
            </Tooltip.Button>
            <PanelTitle
              ref={heading}
              tabIndex={-1}
              size="sm"
              aria-level={2}
              style={{ flexBasis: 0 }}
            >
              {t(`report.${opened.period}`)}
            </PanelTitle>
          </Toolbar>
        ) : (
          <Toolbar label={t("capture.label")}>
            <Hang>
              <SegmentedControl
                aria-label={t("capture.period.label")}
                value={period}
                onValueChange={setPeriod}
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
              disabled={busy}
              focusableWhenDisabled
              onClick={() => archive.save(period)}
              variant="primary"
              isPending={saving}
            >
              {t(saving ? "capture.saving" : "capture.save")}
            </Button>
          </Toolbar>
        )
      }
    >
      <p role="status" {...stylex.props(vocab.spoken)}>
        {archive.said}
      </p>
      {!removing && feedback}
      {opened && (
        <SavedReport
          key={opened.id}
          context={context}
          operations={archive.operations}
          header={opened}
          name={nameOf(opened)}
          removeButton={removeButton}
          busy={busy}
          onRemove={() => archive.askToRemove(opened)}
          t={t}
          fmt={fmt}
        />
      )}
      <div hidden={Boolean(opened)}>
        {!reports && !reading.error && (
          <p role="status">{t("common.loading")}</p>
        )}
        {reading.error && (
          <Notice
            status="danger"
            title={t(reports ? "common.outOfDate" : "read.failed")}
            action={{
              label: t("common.retry"),
              onClick: reading.reload,
              isPending: reading.loading,
            }}
          >
            {reading.error}
          </Notice>
        )}
        {reports &&
          (reports.length ? (
            <SavedReports
              reports={reports}
              nameOf={nameOf}
              onOpen={open}
              t={t}
            />
          ) : (
            <EmptyState title={t("archive.empty.title")} />
          ))}
      </div>
      <DialogPresence>
        {removing && (
          <RemovalDialog
            report={removing}
            nameOf={nameOf}
            feedback={feedback}
            archive={archive}
            // The list takes the focus once the report is gone.
            finalFocus={() => removeButton.current ?? false}
            onConfirm={() => archive.confirmRemoval(removing)}
            t={t}
          />
        )}
      </DialogPresence>
    </Panel>
  );
}
