import type { ReactNode } from "react";
import { confirmationIssue, type Translate } from "@flame/component-sdk";
import {
  ConfirmDialog,
  Notice,
  RecordExcerpt,
  TextEditorDialog,
  type ConfirmDialogProps,
} from "@flame/ui";
import type { MemoryItem, MemoryState, Task } from "./useMemory";

// A memory keeps its lines.
const VERBATIM = { whiteSpace: "pre-wrap", overflowWrap: "anywhere" } as const;

interface TaskProps {
  memory: MemoryState;
  feedback: ReactNode;
  finalFocus: ConfirmDialogProps["finalFocus"];
  t: Translate;
}

export function MemoryEditor({
  task,
  memory: {
    place,
    scope,
    items,
    latest,
    overtaken,
    sent,
    busy,
    running,
    write,
    save,
    close,
  },
  feedback,
  finalFocus,
  t,
}: TaskProps & { task: Exclude<Task, { kind: "delete" }> }) {
  const missing = task.kind === "edit" && !latest;
  return (
    <TextEditorDialog
      open
      title={
        task.kind === "edit"
          ? t("edit")
          : t(`add.${scope === "user" ? "user" : place}`)
      }
      feedback={
        <>
          {missing && items && !busy ? (
            <Notice status="warning">{t("refused.gone")}</Notice>
          ) : (
            feedback
          )}
          {overtaken && (
            <Notice status="warning" title={t("edit.overtaken")}>
              <span style={VERBATIM}>{latest?.content}</span>
            </Notice>
          )}
        </>
      }
      value={task.text}
      onValueChange={write}
      error={sent?.problem?.field ? sent.problem.text : undefined}
      // Saving a proposal accepts it.
      submitLabel={t(
        latest?.status === "pending" ? "save.approve" : "common.save",
      )}
      cancelLabel={t("common.cancel")}
      isPending={running}
      readOnly={busy || missing}
      disabled={busy || missing}
      finalFocus={finalFocus}
      onSubmit={save}
      onClose={close}
    />
  );
}

export function MemoryDeletion({
  item,
  memory: { latest, busy, running, remove, close, sent },
  feedback,
  finalFocus,
  t,
}: TaskProps & { item: MemoryItem }) {
  return (
    <ConfirmDialog
      open
      title={t("delete.title")}
      description={t("delete.notice")}
      confirmLabel={t("common.delete")}
      cancelLabel={t("common.cancel")}
      destructive
      isPending={running}
      disabled={busy}
      finalFocus={finalFocus}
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
      onConfirm={() => remove(item)}
      onCancel={close}
    >
      <RecordExcerpt>{item.content}</RecordExcerpt>
    </ConfirmDialog>
  );
}
