import { useMemo, useState } from "react";
import {
  SnapshotStatus,
  useTranslator,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { Trash } from "@flame/icons/react";
import {
  Announcement,
  Button,
  DialogPresence,
  EmptyState,
  Hang,
  Icon,
  Notice,
  PanelHeader,
  RecordActions,
  RecordPanel,
  SegmentedControl,
  Toolbar,
  Tooltip,
  useFocusReturn,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import {
  makeFormatters,
  PERIODS,
  reportNames,
  type BoundContext,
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
  const { reading, removing, problem, busy, running } = archive;
  const { report: opened, row } = archive.opened ?? {};
  const reports = reading.value;
  const [period, setPeriod] = useState<Period>("daily");
  const nameOf = reportNames([...(reports ?? []), opened, removing], fmt);
  const { openedFrom, finalFocus } = useFocusReturn();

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
    <RecordPanel
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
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
            disabled={busy}
            focusableWhenDisabled
            onClick={() => archive.save(period)}
            variant="primary"
            isPending={saving}
          >
            {t(saving ? "capture.saving" : "capture.save")}
          </Button>
        </Toolbar>
      }
      opened={
        opened &&
        row && {
          id: opened.id,
          row,
          title: t(`report.${opened.period}`),
          backLabel: t("report.back"),
          onBack: archive.close,
          children: (
            <>
              <RecordActions>
                <Tooltip.Button
                  aria-label={t("report.remove")}
                  variant="ghost"
                  isIconOnly
                  disabled={busy}
                  focusableWhenDisabled
                  onClick={(event) => {
                    openedFrom(event.currentTarget, row);
                    archive.askToRemove(opened);
                  }}
                >
                  <Icon glyph={Trash} />
                </Tooltip.Button>
              </RecordActions>
              <SavedReport
                context={context}
                operations={archive.operations}
                header={opened}
                name={nameOf(opened)}
                t={t}
                fmt={fmt}
              />
            </>
          ),
        }
      }
      feedback={
        <>
          <Announcement>{archive.said}</Announcement>
          {!removing && feedback}
        </>
      }
    >
      <SnapshotStatus snapshot={reading} failed={t("read.failed")} t={t} />
      {reports &&
        (reports.length ? (
          <SavedReports
            reports={reports}
            nameOf={nameOf}
            onOpen={archive.open}
            t={t}
          />
        ) : (
          <EmptyState title={t("archive.empty.title")} />
        ))}
      <DialogPresence>
        {removing && (
          <RemovalDialog
            report={removing}
            nameOf={nameOf}
            feedback={feedback}
            archive={archive}
            finalFocus={finalFocus}
            onConfirm={() => archive.confirmRemoval(removing)}
            t={t}
          />
        )}
      </DialogPresence>
    </RecordPanel>
  );
}
