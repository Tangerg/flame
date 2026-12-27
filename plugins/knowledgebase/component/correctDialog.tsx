import { useRef, useState } from "react";
import {
  SnapshotStatus,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  FormDialog,
  RevisionChoice,
  TextEditorField,
  type RevisionSide,
} from "@flame/ui";
import { running, type DialogProps } from "./dialogProps";
import type { Material, MaterialPage } from "./operations";
import { refusalCode, refusalText } from "./refusals";
import type { Task } from "./tasks";
import type { MaterialReading } from "./useMaterial";

type Correction = Extract<Task, { kind: "correct" }>;

interface PageEdit {
  revision: number;
  original: string;
  text: string;
  review?: "changed" | "choosing" | RevisionSide;
}

function reconcile(edit: PageEdit, page: MaterialPage): PageEdit {
  const changed = edit.text !== edit.original;
  const overlap =
    changed &&
    edit.text !== page.text &&
    (edit.review || edit.original !== page.text);
  return {
    revision: page.document.revision,
    original: page.text,
    text: changed ? edit.text : page.text,
    review: overlap ? "changed" : undefined,
  };
}

function samePDF(before: Material, after: Material) {
  const a = before.pdf;
  const b = after.pdf;
  return (
    a &&
    b &&
    before.id === after.id &&
    before.project === after.project &&
    a.installationId === b.installationId &&
    a.id === b.id &&
    a.revision === b.revision &&
    a.render === b.render
  );
}

export function CorrectDialog({
  context,
  task,
  latest,
  reading,
  onSave,
  ...dialog
}: DialogProps & {
  context: WorkbenchContext;
  task: Correction;
  latest?: Material;
  reading: MaterialReading;
  onSave(text: string, revision: number): void;
}) {
  const { command, t } = dialog;
  const editor = useRef<HTMLTextAreaElement>(null);
  const { material, page } = task;
  const [edit, setEdit] = useState<PageEdit>({
    revision: material.revision,
    original: task.text,
    text: task.text,
  });
  const { revision, original, text, review } = edit;
  const [sent, setSent] = useState<number>();
  const refusal = refusalCode(command.error);
  const refused = refusal === "revision_conflict" && sent === revision;
  const changed = latest && latest.revision > revision;
  const checking =
    !command.busy &&
    latest &&
    samePDF(material, latest) &&
    (changed || refused);
  const visible = changed && reading.follows(material.id, page);
  const subject =
    checking && !visible ? [revision, latest.revision].join("/") : "";
  const read = useRuntimeSnapshot<MaterialPage | undefined>(
    context,
    [],
    async (signal) =>
      subject ? reading.readLatest(material.id, page, signal) : undefined,
    subject,
  );
  const snapshot = visible
    ? reading
    : {
        ...read,
        value: read.lastReadSubject === subject ? read.value : undefined,
        error: read.lastReadSubject === subject ? read.error : undefined,
      };
  const result =
    checking && snapshot.error === undefined ? snapshot.value : undefined;
  function invalidation() {
    if (command.busy) return false;
    if (
      !latest ||
      refusal === "not_found" ||
      refusal === "retired_document" ||
      (checking && refusalCode(snapshot.error) === "not_found")
    )
      return t("material.gone");
    if (
      !samePDF(material, latest) ||
      (result && !samePDF(material, result.document))
    )
      return t("page.replaced");
    if (
      result &&
      (result.page !== page ||
        result.document.revision <= revision ||
        result.document.revision < latest.revision)
    )
      return t("common.confirmChanged");
    return false;
  }
  const invalidated = invalidation();
  if (result && !invalidated) setEdit(reconcile(edit, result));
  const pending = checking && !result;
  const comparing = !invalidated && review && review !== "changed";
  const title = t("page.correct.title", { page });
  const form = running(dialog);
  function description() {
    if (comparing) return;
    if (review) return t("page.changed");
    if (refusal === "revision_conflict" && !pending)
      return t(text === original ? "page.same" : "page.unsaved");
    return t("page.correct.hint");
  }
  return (
    <FormDialog
      {...form}
      size="xl"
      title={title}
      description={description()}
      invalidated={invalidated}
      feedback={
        pending ? (
          <SnapshotStatus
            snapshot={snapshot}
            failed={t("page.failed", { page })}
            finalFocus={editor}
            explain={refusalText}
            t={t}
          />
        ) : (
          refusal !== "revision_conflict" && form.feedback
        )
      }
      submitLabel={t(
        comparing ? "page.continue" : review ? "page.compare" : "common.save",
      )}
      disabled={
        command.busy ||
        pending ||
        (comparing ? review === "choosing" : text === original)
      }
      onSubmit={() => {
        if (review) {
          if (review === "changed") setEdit({ ...edit, review: "choosing" });
          else if (review !== "choosing") {
            command.dismiss();
            setEdit({
              revision,
              original,
              text: review === "mine" ? text : original,
            });
            setSent(undefined);
          }
          return;
        }
        setSent(revision);
        if (text.trim()) onSave(text, revision);
      }}
    >
      {comparing ? (
        <RevisionChoice
          autoFocus
          label={t("page.changed")}
          mine={{
            label: t("common.keepMine"),
            text: text.trim() ? text : t("page.blank"),
          }}
          theirs={{
            label: t("common.keepCurrent"),
            text: original.trim() ? original : t("page.blank"),
          }}
          disabled={pending}
          value={review === "choosing" ? undefined : review}
          onValueChange={(side) => setEdit({ ...edit, review: side })}
        />
      ) : (
        <TextEditorField
          title={title}
          font="mono"
          inputRef={editor}
          autoFocus
          value={text}
          disabled={command.running}
          readOnly={command.unanswered || !!invalidated}
          onValueChange={(value) => {
            if (!refused) command.leave();
            setEdit({ ...edit, text: value });
          }}
          error={
            sent === revision && !text.trim()
              ? t("page.correct.missing")
              : undefined
          }
        />
      )}
    </FormDialog>
  );
}
