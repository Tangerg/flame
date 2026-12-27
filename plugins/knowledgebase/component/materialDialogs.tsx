import { useState } from "react";
import {
  CommandStatus,
  failureText,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  Checkbox,
  ConfirmDialog,
  FileField,
  FormDialog,
  FormField,
  Input,
  Notice,
  SegmentedControl,
  Select,
  TextArea,
  TextEditorDialog,
} from "@flame/ui";
import { running, type DialogProps } from "./dialogProps";
import { DocumentField } from "./documentField";
import type { DocumentReference } from "./documentReference";
import { MAX_TEXT, type Input as Request, type Material } from "./operations";
import { refusalCode, refusalText } from "./refusals";

const TEXT_FILES = ".txt,.md,text/plain,text/markdown";
const MAX_TITLE = 256;

type ReadText = { text: string } | { problem: string };

/** The text of a file with plain line ends, or why it cannot be taken. */
async function readText(file: File): Promise<ReadText> {
  // No character takes more than four bytes.
  if (file.size > 4 * MAX_TEXT) return { problem: "file.long" };
  const bytes = await file.arrayBuffer().catch(() => undefined);
  if (!bytes) return { problem: "file.unreadable" };
  let text: string;
  try {
    text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return { problem: "file.encoding" };
  }
  text = text.replaceAll(/\r\n?/g, "\n");
  if (!text.trim()) return { problem: "file.blank" };
  return [...text].length > MAX_TEXT ? { problem: "file.long" } : { text };
}

const KINDS = ["text", "pdf"] as const;

/** What a refusal says about the PDF that was asked for. */
const ABOUT_PDF = new Set(["not_found", "pdf_project", "pdf_text_truncated"]);

type Content = Omit<Request<"importText">["content"], "id" | "project">;

/** Adds a material, or the next version of one. */
export function MaterialDialog({
  material,
  invalidated,
  onText,
  onPDF,
  locale,
  ...dialog
}: DialogProps & {
  /** The one to replace. It stays of its kind. */
  material?: Material;
  invalidated?: string | false;
  onText(content: Content, isShared: boolean): void;
  onPDF(
    selection: Pick<Request<"importPDF">, "source" | "firstPageText">,
  ): void;
  locale: string;
}) {
  const { command, t } = dialog;
  const [kind, setKind] = useState<(typeof KINDS)[number]>(
    material?.pdf ? "pdf" : "text",
  );
  const [chosen, setChosen] = useState<{ file: File; read?: ReadText }>();
  const [title, setTitle] = useState(material?.title ?? "");
  const [isShared, setShared] = useState(false);
  const [pdf, setPDF] = useState<DocumentReference>();
  const [firstPage, setFirstPage] = useState<string>();
  const [sent, setSent] = useState(false);

  const code = refusalCode(command.error);
  if (code === "pdf_text_required" && firstPage === undefined) {
    setFirstPage("");
    setSent(false);
  }
  const isAboutPDF = kind === "pdf" && ABOUT_PDF.has(code ?? "");
  const read = chosen?.read;
  const locked = !!invalidated || command.busy;

  function choose(file: File | undefined) {
    command.dismiss();
    setChosen(file && { file });
    if (file)
      void readText(file).then((read) =>
        setChosen((current) =>
          current?.file === file ? { file, read } : current,
        ),
      );
  }

  function submit() {
    setSent(true);
    if (kind === "text") {
      if (!chosen || !read || "problem" in read) return;
      const { name } = chosen.file;
      onText(
        { title: title.trim() || name, source: name, text: read.text },
        isShared,
      );
    } else {
      if (!pdf?.render || (firstPage !== undefined && !firstPage.trim()))
        return;
      onPDF({
        source: { ...pdf.artifact, render: pdf.render },
        ...(firstPage && { firstPageText: firstPage }),
      });
    }
  }

  return (
    <FormDialog
      {...running(dialog)}
      {...((isAboutPDF || code === "pdf_text_required") && {
        feedback: undefined,
      })}
      title={
        material ? t("replace.title", { title: material.title }) : t("add")
      }
      invalidated={invalidated}
      description={
        material && t(material.project ? "replace.hint" : "replace.sharedHint")
      }
      submitLabel={t(material ? "replace" : "add.confirm")}
      onSubmit={submit}
    >
      {!material && (
        <FormField label={t("add.kind")}>
          <SegmentedControl
            value={kind}
            disabled={locked}
            onValueChange={(kind) => {
              command.dismiss();
              setKind(kind);
            }}
          >
            {KINDS.map((value) => (
              <SegmentedControl.Item key={value} value={value}>
                {t(`add.${value}`)}
              </SegmentedControl.Item>
            ))}
          </SegmentedControl>
        </FormField>
      )}
      {kind === "text" ? (
        <>
          <FormField
            label={t("file")}
            hint={t("file.hint")}
            error={
              read && "problem" in read
                ? t(read.problem, { limit: MAX_TEXT })
                : sent && !chosen && t("file.missing")
            }
          >
            <FileField
              accept={TEXT_FILES}
              disabled={locked}
              placeholder={t("common.chooseFile")}
              clearLabel={t("common.removeFile")}
              locale={locale}
              value={chosen?.file}
              onValueChange={choose}
            />
          </FormField>
          <FormField label={t("material.title")} hint={t("material.titleHint")}>
            <Input
              value={title}
              readOnly={locked}
              maxLength={MAX_TITLE}
              placeholder={chosen?.file.name}
              onChange={({ target }) => setTitle(target.value)}
            />
          </FormField>
          {!material && (
            <Checkbox
              checked={isShared}
              onCheckedChange={setShared}
              disabled={locked}
            >
              {t("add.shared")}
            </Checkbox>
          )}
        </>
      ) : (
        <>
          <DocumentField
            value={pdf}
            readOnly={locked}
            error={
              isAboutPDF
                ? refusalText(command.error, t)
                : pdf
                  ? !pdf.render && t("pdf.unrendered")
                  : sent && t("document.missing")
            }
            onValueChange={(pdf) => {
              command.dismiss();
              setPDF(pdf);
              setFirstPage(undefined);
              setSent(false);
            }}
            t={t}
          />
          {firstPage !== undefined && (
            <FormField
              label={t("pdf.firstPage")}
              hint={t("pdf.firstPageHint")}
              error={sent && !firstPage.trim() && t("pdf.firstPageMissing")}
            >
              <TextArea
                rows={4}
                autoFocus
                value={firstPage}
                readOnly={locked}
                onChange={({ target }) => {
                  setFirstPage(target.value);
                  setSent(false);
                }}
              />
            </FormField>
          )}
        </>
      )}
    </FormDialog>
  );
}

export function MoveDialog({
  context,
  projectId,
  material: { title },
  invalidated,
  onMove,
  ...dialog
}: DialogProps & {
  context: WorkbenchContext;
  projectId: string;
  material: Material;
  invalidated: string | false;
  onMove(target: string): void;
}) {
  const { command, t } = dialog;
  const [target, setTarget] = useState<string>();
  const [sent, setSent] = useState(false);
  const projects = useRuntimeSnapshot(
    context,
    [{ name: "projects" }],
    (signal) =>
      context.runtime.projects
        .list({ archived: false }, signal)
        .autoPagingToArray(),
  );
  const others = projects.value?.filter(({ id }) => id !== projectId);
  const selected = others?.find(({ id }) => id === target);
  const unavailable = !!target && !selected;
  return (
    <FormDialog
      {...running(dialog)}
      title={t("move.title", { title })}
      invalidated={invalidated}
      description={t("move.hint")}
      feedback={
        projects.error !== undefined && !command.unanswered ? (
          <Notice
            status="danger"
            action={{
              label: t("common.retry"),
              onClick: projects.reload,
              isPending: projects.loading,
            }}
          >
            {failureText(projects.error, t)}
          </Notice>
        ) : (
          <CommandStatus command={command} explain={refusalText} t={t} />
        )
      }
      submitLabel={t("move.confirm")}
      disabled={
        command.busy ||
        !others?.length ||
        unavailable ||
        projects.error !== undefined
      }
      onSubmit={() => {
        setSent(true);
        if (selected) onMove(selected.id);
      }}
    >
      <FormField
        label={t("move.project")}
        hint={others?.length === 0 && t("move.noProject")}
        error={
          !!others?.length &&
          !selected &&
          (sent || unavailable) &&
          t("move.missing")
        }
      >
        <Select
          value={selected?.id ?? null}
          placeholder={t("move.choose")}
          disabled={!!invalidated || command.busy || !others?.length}
          options={(others ?? []).map(({ id, name }) => ({
            value: id,
            label: name,
          }))}
          search={{ label: t("common.search"), empty: t("common.noMatches") }}
          onValueChange={setTarget}
        />
      </FormField>
    </FormDialog>
  );
}

export function DeleteDialog({
  material: { title, project },
  invalidated,
  command,
  finalFocus,
  onDelete,
  onClose,
  t,
}: DialogProps & {
  material: Material;
  invalidated: string | false;
  onDelete(): void;
}) {
  return (
    <ConfirmDialog
      open
      destructive
      title={t("delete.title", { title })}
      description={t(project ? "delete.hint" : "delete.sharedHint")}
      invalidated={invalidated}
      feedback={<CommandStatus command={command} explain={refusalText} t={t} />}
      confirmLabel={t("common.delete")}
      cancelLabel={t("common.cancel")}
      isPending={command.running}
      disabled={command.busy}
      finalFocus={finalFocus}
      onConfirm={onDelete}
      onCancel={onClose}
    />
  );
}

/** Writes what a page of a PDF says, where its text was read wrongly or not at all. */
export function CorrectDialog({
  material: { revision },
  page,
  text: read,
  base: started,
  onSave,
  ...dialog
}: DialogProps & {
  material: Material;
  page: number;
  text: string;
  base: number;
  onSave(text: string, base: number): void;
}) {
  const { command, t } = dialog;
  const [text, setText] = useState(read);
  const [base, setBase] = useState(started);
  const [sent, setSent] = useState(false);
  const isOvertaken = revision !== base && !command.busy;
  return (
    <TextEditorDialog
      {...running(dialog)}
      title={t("page.correct.title", { page })}
      description={t("page.correct.hint")}
      feedback={
        isOvertaken ? (
          <Notice
            status="warning"
            action={{
              label: t("page.overtaken.go"),
              onClick: () => {
                command.dismiss();
                setBase(revision);
              },
            }}
          >
            {t("page.overtaken")}
          </Notice>
        ) : (
          <CommandStatus command={command} explain={refusalText} t={t} />
        )
      }
      disabled={command.busy || isOvertaken}
      readOnly={command.unanswered}
      font="mono"
      submitLabel={t("common.save")}
      value={text}
      onValueChange={(text) => {
        // What is written from now on is not part of an unanswered command.
        command.leave();
        setText(text);
      }}
      error={sent && !text.trim() ? t("page.correct.missing") : undefined}
      onSubmit={() => {
        setSent(true);
        if (text.trim()) onSave(text, base);
      }}
    />
  );
}
