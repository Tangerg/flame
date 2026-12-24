import * as stylex from "@stylexjs/stylex";
import { useEffect, useState } from "react";
import {
  useSessionOpener,
  useTranslator,
  type PluginComponentProps,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  DialogPresence,
  Notice,
  Panel,
  PanelHeader,
  useFocusReturn,
  vocab,
} from "@flame/ui";
import { Controls } from "./controls";
import { ScheduleDeletion, ScheduleEditor } from "./dialogs";
import type { Fields } from "./fields";
import { ScheduleList } from "./list";
import { DEFAULT_MODEL } from "./modelFields";
import { readerZone, repeatText } from "./repeat";
import type { Template } from "./templates";
import { useFilters } from "./useFilters";
import { useSchedules, type Schedule, type Task } from "./useSchedules";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const DAILY_AT_NINE = "0 9 * * *";

export function Schedules(props: PluginComponentProps) {
  return <SchedulesPanel {...props} />;
}

export function ProjectSchedules(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(CATALOGS, locale);
  const [projectId, setProjectId] = useState<string>();
  useEffect(
    () => context.views?.subscribeTarget(setProjectId),
    [context.views],
  );
  return projectId ? (
    <SchedulesPanel key={projectId} {...props} projectId={projectId} />
  ) : (
    <p role="status">{t("project.choose")}</p>
  );
}

function SchedulesPanel({
  context,
  locale,
  projectId,
}: PluginComponentProps & { projectId?: string }) {
  const t = useTranslator(CATALOGS, locale);
  const schedules = useSchedules(context, t, projectId);
  const { reading, items, projects, task, latest, sent, unanswered } =
    schedules;
  const projectOf = (item: Schedule) =>
    projects.find(({ id }) => id === item.projectId)?.name;
  const filters = useFilters((item) =>
    [
      item.id,
      item.title,
      item.instructions,
      item.cwd,
      projectOf(item),
      repeatText(item.cron, locale, t),
    ].join("\n"),
  );
  const { openedFrom, finalFocus } = useFocusReturn();
  const shown = items?.filter(filters.keeps);
  const title = t(projectId ? "panel.project" : "panel.title");

  function open(next: Task, opener: HTMLElement) {
    openedFrom(opener);
    schedules.begin(next);
  }

  function add(opener: HTMLElement, template?: Template) {
    const { project, workspace } = context;
    // The folder in view belongs to the project in view.
    const here = projectId === undefined || project?.id === projectId;
    const initial: Fields = {
      title: template ? t(`template.${template.id}.title`) : "",
      instructions: template ? t(`template.${template.id}.instructions`) : "",
      cron: template?.cron ?? DAILY_AT_NINE,
      timeZone: readerZone(),
      projectId: projectId ?? project?.id ?? "",
      cwd: (here && workspace?.hostPath) || "",
      modelSelection: DEFAULT_MODEL,
    };
    open({ kind: "add", initial }, opener);
  }

  // A dialog answers for its own command, and for one that keeps it waiting.
  const inDialog = task !== undefined && (unanswered || sent?.fromTask);
  const notice = unanswered ? (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: () => void schedules.check(),
        isPending: schedules.checking,
      }}
    >
      {sent?.problem?.text}
    </Notice>
  ) : sent?.sessionId ? (
    <RunStarted sessionId={sent.sessionId} context={context} t={t} />
  ) : (
    sent?.problem &&
    !sent.problem.unknown &&
    !(inDialog && sent.problem.field) && (
      <Notice status="danger" title={sent.problem.title}>
        {sent.problem.text}
      </Notice>
    )
  );
  const beside = inDialog
    ? undefined
    : shown?.find(({ id }) => id === sent?.id);
  const dialog = {
    schedules,
    feedback: inDialog && notice,
    finalFocus,
    t,
  };

  return (
    <Panel
      label={title}
      header={<PanelHeader title={title} />}
      view={filters.view}
      controls={
        <Controls filters={filters} disabled={unanswered} onAdd={add} t={t} />
      }
    >
      <p role="status" {...stylex.props(vocab.spoken)}>
        {schedules.said}
      </p>
      {!items && !reading.error && <p role="status">{t("common.loading")}</p>}
      {reading.error && (
        <Notice
          status="danger"
          title={t(items ? "common.outOfDate" : "read.failed")}
          action={{
            label: t("common.retry"),
            onClick: reading.reload,
            isPending: reading.loading,
          }}
        >
          {reading.error}
        </Notice>
      )}
      {!inDialog && !beside && notice}
      {items && shown && (
        <ScheduleList
          items={items}
          shown={shown}
          filters={filters}
          schedules={schedules}
          projectOf={projectOf}
          context={context}
          locale={locale}
          feedback={beside && { id: beside.id, notice }}
          open={open}
          t={t}
        />
      )}
      <DialogPresence>
        {task &&
          (task.kind === "delete" ? (
            <ScheduleDeletion {...dialog} item={latest ?? task.item} />
          ) : (
            <ScheduleEditor
              {...dialog}
              task={task}
              choosesProject={projectId === undefined}
              context={context}
              locale={locale}
            />
          ))}
      </DialogPresence>
    </Panel>
  );
}

function RunStarted({
  sessionId,
  context,
  t,
}: {
  sessionId: string;
  context: WorkbenchContext;
  t: Translate;
}) {
  const { open, opening, failure } = useSessionOpener(context, t);
  return failure ? (
    <Notice status="warning">{failure.text}</Notice>
  ) : (
    <Notice
      status="success"
      action={
        open && {
          label: t("common.openSession"),
          onClick: () => open(sessionId),
          isPending: opening,
        }
      }
    >
      {t("run.started")}
    </Notice>
  );
}
