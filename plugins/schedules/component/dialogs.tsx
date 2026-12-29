import { useState, type ReactNode } from "react";
import type { Project } from "@flame/runtime-client/wire";
import {
  confirmationIssue,
  useLocalFolders,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  ConfirmDialog,
  FolderField,
  FormDialog,
  FormField,
  FormRow,
  Input,
  Notice,
  Select,
  TextArea,
  type FormDialogProps,
} from "@flame/ui";
import {
  changesTo,
  fieldsOf,
  nameOf,
  trimmed,
  type Fields,
  type Schedule,
} from "./fields";
import { ModelFields } from "./modelFields";
import { readerZone } from "./repeat";
import { RepeatFields } from "./repeatFields";
import type { SchedulesState, Task } from "./useSchedules";

interface TaskProps {
  schedules: SchedulesState;
  feedback: ReactNode;
  finalFocus: FormDialogProps["finalFocus"];
  t: Translate;
}

const LABELS: Readonly<Record<string, string>> = {
  title: "field.title",
  instructions: "field.instructions",
  cron: "field.repeat",
  timeZone: "field.timeZone",
  projectId: "field.project",
  folder: "field.folder",
  modelSelection: "field.model",
} satisfies Record<keyof Fields, string>;

const NO_PROJECT = "none";

function projectOptions(
  projects: readonly Project[],
  chosen: string,
  t: Translate,
) {
  const offered = projects.filter(
    ({ id, archived }) => !archived || id === chosen,
  );
  return [
    { value: NO_PROJECT, label: t("project.none") },
    ...offered.map(({ id, name }) => ({ value: id, label: name })),
    ...(chosen && !offered.some(({ id }) => id === chosen)
      ? [{ value: chosen, label: t("project.unlisted") }]
      : []),
  ];
}

function timeZoneOptions(chosen: string, t: Translate) {
  const local = readerZone();
  return [
    ...new Set([local, "UTC", chosen, ...Intl.supportedValuesOf("timeZone")]),
  ].map((zone) => ({
    value: zone,
    label: zone.replaceAll("_", " "),
    description: zone === local ? t("timeZone.local") : undefined,
    keywords: [zone],
  }));
}

/** Edit only the fields changed since the reviewed schedule was opened. */
export function ScheduleEditor({
  task,
  schedules: {
    projects,
    items,
    latest,
    sent,
    busy,
    running,
    unanswered,
    amend,
    save,
    close,
  },
  choosesProject,
  feedback,
  finalFocus,
  context,
  locale,
  t,
}: TaskProps & {
  task: Exclude<Task, { kind: "delete" }>;
  choosesProject: boolean;
  context: WorkbenchContext;
  locale: string;
}) {
  const folders = useLocalFolders(context);
  const [entered, setEntered] = useState<Partial<Fields>>({});
  const [missingDay, setMissingDay] = useState(false);
  const missing = task.kind === "edit" && !latest;
  const saved =
    task.kind === "add" ? task.initial : fieldsOf(latest ?? task.item);
  const shown = { ...saved, ...entered };
  const changes = trimmed(entered);
  // What someone else wrote meanwhile stands wherever nothing was entered.
  const updated =
    task.kind === "edit" ? changesTo(fieldsOf(task.item), saved) : {};
  const overtaken = Object.keys(changesTo(saved, changes)).filter(
    (field) => field in updated,
  );
  const refusal = (field: keyof Fields) =>
    sent?.problem?.field === field ? sent.problem.text : undefined;
  const disabled = running || unanswered;
  function enter(change: Partial<Fields>) {
    amend(change);
    setEntered((current) => ({ ...current, ...change }));
  }
  return (
    <FormDialog
      open
      resumeOnShow
      size="lg"
      title={
        task.kind === "add" ? t("new") : t("edit", { name: nameOf(task.item) })
      }
      feedback={
        <>
          {missing && items && !busy ? (
            <Notice status="warning">{t("refused.gone")}</Notice>
          ) : (
            !(sent?.problem?.conflict && overtaken.length > 0) && feedback
          )}
          {overtaken.length > 0 && (
            <Notice status="warning">
              {t("edit.overtaken", {
                fields: new Intl.ListFormat(locale).format(
                  overtaken.map((field) => t(LABELS[field]!)),
                ),
              })}
            </Notice>
          )}
        </>
      }
      submitLabel={t(task.kind === "add" ? "create" : "common.save")}
      cancelLabel={t("common.cancel")}
      isPending={running}
      disabled={busy || missing}
      finalFocus={finalFocus}
      onSubmit={() => {
        if (!missingDay) save({ ...saved, ...changes });
      }}
      onClose={close}
    >
      <FormField label={t("field.title")}>
        <Input
          value={shown.title}
          placeholder={t("field.title.placeholder")}
          disabled={disabled}
          onChange={({ target }) => enter({ title: target.value })}
        />
      </FormField>
      <FormField
        label={t("field.instructions")}
        error={refusal("instructions")}
      >
        <TextArea
          value={shown.instructions}
          rows={4}
          disabled={disabled}
          onChange={({ target }) => enter({ instructions: target.value })}
        />
      </FormField>
      <FormRow>
        <RepeatFields
          cron={shown.cron}
          missingDay={missingDay}
          onMissingDayChange={setMissingDay}
          error={refusal("cron")}
          disabled={disabled}
          onChange={(cron) => enter({ cron })}
          locale={locale}
          t={t}
        />
        <FormField label={t("field.timeZone")} error={refusal("timeZone")}>
          <Select
            value={shown.timeZone}
            disabled={disabled}
            onValueChange={(timeZone) => enter({ timeZone })}
            options={timeZoneOptions(shown.timeZone, t)}
            search={{
              label: t("timeZone.search"),
              empty: t("common.noMatches"),
            }}
          />
        </FormField>
        {choosesProject && (
          <FormField label={t("field.project")} error={refusal("projectId")}>
            <Select
              value={shown.projectId || NO_PROJECT}
              disabled={disabled}
              onValueChange={(projectId) =>
                enter({ projectId: projectId === NO_PROJECT ? "" : projectId })
              }
              options={projectOptions(projects, shown.projectId, t)}
              search={{
                label: t("common.search"),
                empty: t("common.noMatches"),
              }}
            />
          </FormField>
        )}
      </FormRow>
      <FolderField
        label={t("field.folder")}
        paths={folders.paths}
        placeholder={t("field.folder.placeholder")}
        value={shown.folder.hostPath}
        error={refusal("folder")}
        disabled={disabled}
        onValueChange={(path) => enter({ folder: folders.select(path) })}
      />
      <ModelFields
        value={shown.modelSelection}
        error={refusal("modelSelection")}
        disabled={disabled}
        onChange={(modelSelection) => enter({ modelSelection })}
        context={context}
        t={t}
      />
    </FormDialog>
  );
}

/** Confirm removal of the reviewed schedule revision. */
export function ScheduleDeletion({
  item,
  schedules: { busy, running, remove, close, sent, latest },
  feedback,
  finalFocus,
  t,
}: TaskProps & { item: Schedule }) {
  return (
    <ConfirmDialog
      open
      title={t("delete.title", { name: nameOf(item) })}
      description={t("delete.notice")}
      confirmLabel={t("common.delete")}
      cancelLabel={t("common.cancel")}
      destructive
      isPending={running}
      disabled={busy}
      invalidated={
        !busy &&
        confirmationIssue(
          t,
          item.revision,
          latest?.revision,
          sent?.problem?.conflict,
        )
      }
      feedback={feedback}
      finalFocus={finalFocus}
      onConfirm={() => remove(item)}
      onCancel={close}
    />
  );
}
