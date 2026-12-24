import * as stylex from "@stylexjs/stylex";
import { useTranslator, type PluginComponentProps } from "@flame/component-sdk";
import {
  DialogPresence,
  Notice,
  Panel,
  PanelHeader,
  useFocusReturn,
  vocab,
} from "@flame/ui";
import { Controls } from "./controls";
import { MemoryDeletion, MemoryEditor } from "./dialogs";
import { MemoryList } from "./list";
import { useFilters } from "./useFilters";
import { useMemory, type Task } from "./useMemory";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function Memory({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const memory = useMemory(context, t);
  const filters = useFilters();
  const { openedFrom, finalFocus } = useFocusReturn();
  const { reading, items, task, sent } = memory;
  const problem = sent?.problem;
  const shown = items?.filter(filters.keeps);

  function open(next: Task, opener: HTMLElement) {
    openedFrom(opener);
    memory.begin(next);
  }

  const notice = memory.unanswered ? (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: () => void memory.check(),
        isPending: memory.checking,
      }}
    >
      {problem?.text}
    </Notice>
  ) : (
    problem &&
    !problem.field &&
    !problem.unknown &&
    // The editor shows what the memory has become.
    !(problem.conflict && memory.overtaken) && (
      <Notice status="danger" title={problem.title}>
        {problem.text}
      </Notice>
    )
  );
  const beside = task ? undefined : shown?.find(({ id }) => id === sent?.id);
  const dialog = { memory, feedback: notice, finalFocus, t };

  return (
    <Panel
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      view={`${memory.shown} ${filters.view}`}
      controls={
        <Controls
          memory={memory}
          filters={filters}
          onAdd={(opener) => open({ kind: "add", text: "" }, opener)}
          t={t}
        />
      }
    >
      <p role="status" {...stylex.props(vocab.spoken)}>
        {memory.said}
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
      {!task && !beside && notice}
      {items && shown && (
        <MemoryList
          items={items}
          shown={shown}
          filters={filters}
          memory={memory}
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
            <MemoryDeletion {...dialog} />
          ) : (
            <MemoryEditor {...dialog} task={task} />
          ))}
      </DialogPresence>
    </Panel>
  );
}
