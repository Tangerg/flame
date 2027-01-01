import { useEffect, useRef, useState } from "react";
import {
  failureText,
  importLabels,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  Callout,
  Facts,
  FormDialog,
  type FormDialogProps,
  FormField,
  FormRow,
  ImportField,
  formatBytes,
  Metadata,
  Notice,
  RecordGroup,
  Select,
  Toolbar,
  TransferProgress,
  Input,
} from "@flame/ui";
import {
  FORMATS,
  emptyProvenance,
  formatSchema,
  type Format,
} from "../contracts/content";
import { FIELD_LIMITS, LIMITS } from "../contracts/limits";
import { DialogNotice, type DialogNoticeState } from "./notices";
import { METHODS } from "../contracts/methods";
import { cleanProvenance, ProvenanceEditor } from "./provenance";
import { boundedInteger, encodeChunk, sha256 } from "./transfer";
import type { Provenance, Revision, Upload } from "./types";
import type { DeliverablesState } from "./useDeliverables";

type ImportState = DialogNoticeState &
  Pick<
    DeliverablesState,
    | "blocked"
    | "refreshUploads"
    | "run"
    | "selectRevision"
    | "signal"
    | "uploads"
  >;

const ACCEPTED_FILES = FORMATS.map((format) => `.${format}`).join(",");

type FileSelection =
  | { kind: "empty"; file?: undefined }
  | { kind: "hashing"; file: File }
  | { kind: "chosen"; file: File; sha256: string }
  | { kind: "rejected"; file: File; error: string };

type Submission =
  | { kind: "idle" }
  | { kind: "transferring"; progress?: { received: number; total: number } }
  | { kind: "failed"; error: string };

type ChosenFile = Extract<FileSelection, { kind: "chosen" }>;

interface Import {
  local: ChosenFile;
  /** The interrupted upload that goes on. */
  uploadId?: string;
  title: string;
  format: Format;
  provenance: Provenance;
}

// An interrupted import resumes its own upload; otherwise a new upload is
// opened for the chosen bytes. Either way it must describe exactly those bytes.
async function resolvedUpload(
  state: ImportState,
  current: Upload[],
  captured: Pick<Import, "uploadId" | "local">,
  t: Translate,
  opened: (uploadId: string) => void,
): Promise<Upload | undefined> {
  let upload: Upload | undefined;
  if (captured.uploadId) {
    upload = current.find((value) => value.id === captured.uploadId);
    if (!upload) throw new Error(t("import.missing"));
  } else {
    upload = await state.run(
      METHODS.upload,
      { size: captured.local.file.size, sha256: captured.local.sha256 },
      (value) => opened(value.id),
    );
    if (!upload) return undefined;
  }
  if (
    upload.sha256 !== captured.local.sha256 ||
    boundedInteger(upload.size, LIMITS.fileBytes) !== captured.local.file.size
  ) {
    throw new Error(t("import.mismatch"));
  }
  return upload;
}

// Appends the bytes the upload has not received, one acknowledged chunk at a
// time; false when a chunk command did not run.
async function appendRemaining(
  state: ImportState,
  upload: Upload,
  local: ChosenFile,
  progress: (received: number) => void,
): Promise<boolean> {
  const size = local.file.size;
  let offset = boundedInteger(upload.received, size);
  progress(offset);
  while (offset < size) {
    state.signal.throwIfAborted();
    const bytes = new Uint8Array(
      await local.file.slice(offset, offset + LIMITS.chunkBytes).arrayBuffer(),
    );
    state.signal.throwIfAborted();
    const result = await state.run(
      METHODS.append,
      { uploadId: upload.id, offset, base64: encodeChunk(bytes) },
      (value) => progress(boundedInteger(value.received, size)),
    );
    if (!result) return false;
    const next = boundedInteger(result.received, size);
    if (
      result.id !== upload.id ||
      result.sha256 !== local.sha256 ||
      next !== offset + bytes.length
    ) {
      throw new Error(
        "deliverables: upload acknowledgement differs from its captured bytes",
      );
    }
    offset = next;
  }
  return true;
}

// Ends early where one of its commands did not run: the page tells why.
async function importFile(
  state: ImportState,
  captured: Import,
  t: Translate,
  on: {
    opened(uploadId: string): void;
    progress(received: number): void;
    imported(revision: Revision): void;
  },
): Promise<void> {
  const current = await state.refreshUploads();
  state.signal.throwIfAborted();
  if (!current) throw new Error(t("import.readRequired"));
  const upload = await resolvedUpload(state, current, captured, t, on.opened);
  if (!upload) return;
  if (!(await appendRemaining(state, upload, captured.local, on.progress))) {
    return;
  }
  const { title, format, provenance } = captured;
  await state.run(
    METHODS.import,
    { title, format, uploadId: upload.id, provenance },
    on.imported,
  );
}

function SubmissionFeedback({
  submission,
  locale,
  t,
}: {
  submission: Submission;
  locale: string;
  t: Translate;
}) {
  return (
    <>
      {submission.kind === "failed" && (
        <Notice status="danger">{submission.error}</Notice>
      )}
      {submission.kind === "transferring" && submission.progress && (
        <TransferProgress
          {...submission.progress}
          label={t("transfer.title")}
          locale={locale}
          formatAmount={(values) => t("transfer.progress", values)}
        />
      )}
    </>
  );
}

export function ImportForm({
  state,
  finalFocus,
  onClose,
  t,
}: {
  state: ImportState;
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  t: Translate;
}) {
  const { locale } = state;
  const [title, setTitle] = useState("");
  const [sent, setSent] = useState(false);
  const [format, setFormat] = useState<Format>("docx");
  const [provenance, setProvenance] = useState(emptyProvenance);
  const [selection, setSelection] = useState<FileSelection>({
    kind: "empty",
  });
  const [submission, setSubmission] = useState<Submission>({ kind: "idle" });
  const [uploadId, setUploadId] = useState<string>();
  const hashingRequest = useRef<AbortController>(undefined);
  useEffect(() => () => hashingRequest.current?.abort(), []);
  const uploads = state.uploads?.value ?? [];
  const transferring = submission.kind === "transferring";
  const blocked = state.blocked || transferring || selection.kind === "hashing";
  const selected = uploads.find((upload) => upload.id === uploadId);

  async function choose(file?: File) {
    hashingRequest.current?.abort();
    const request = new AbortController();
    hashingRequest.current = request;
    setSubmission({ kind: "idle" });
    setSent(false);
    if (!file) {
      setSelection({ kind: "empty" });
      return;
    }
    if (!file.size || file.size > LIMITS.fileBytes) {
      setSelection({
        kind: "rejected",
        file,
        error: t("import.limit", { maximum: LIMITS.fileBytes / 1024 / 1024 }),
      });
      return;
    }
    const signal = AbortSignal.any([state.signal, request.signal]);
    setSelection({ kind: "hashing", file });
    let digest: string;
    try {
      digest = await sha256(new Uint8Array(await file.arrayBuffer()));
    } catch (cause) {
      if (!signal.aborted) {
        setSelection({ kind: "rejected", file, error: failureText(cause, t) });
      }
      return;
    }
    if (signal.aborted) return;
    setSelection({ kind: "chosen", file, sha256: digest });
    const extension = formatSchema.safeParse(
      file.name.split(".").at(-1)?.toLowerCase(),
    );
    if (extension.success) setFormat(extension.data);
    setTitle(
      (previous) =>
        previous ||
        Array.from(file.name.replace(/\.[^.]+$/u, ""))
          .slice(0, FIELD_LIMITS.title)
          .join(""),
    );
  }

  async function submit() {
    setSent(true);
    if (blocked || selection.kind !== "chosen" || !title.trim()) return;
    const captured = {
      local: selection,
      uploadId,
      title: title.trim(),
      format,
      provenance: cleanProvenance(provenance),
    };
    const shown = state.selection;
    setSubmission({ kind: "transferring" });
    let outcome: Submission = { kind: "idle" };
    try {
      await importFile(state, captured, t, {
        opened: setUploadId,
        progress: (received) =>
          setSubmission({
            kind: "transferring",
            progress: { received, total: captured.local.file.size },
          }),
        imported: (revision) => {
          onClose();
          state.selectRevision(revision, shown);
        },
      });
    } catch (cause) {
      outcome = { kind: "failed", error: failureText(cause, t) };
    }
    if (state.signal.aborted) return;
    setSubmission(outcome);
    void state.refreshUploads();
  }

  return (
    <FormDialog
      open
      resumeOnShow
      finalFocus={finalFocus}
      title={t("import.actions")}
      size="lg"
      submitLabel={t(uploadId ? "import.resume" : "import.submit")}
      cancelLabel={t("common.cancel")}
      onSubmit={() => void submit()}
      onClose={onClose}
      disabled={blocked || selection.kind !== "chosen"}
      isPending={transferring}
      secondaryAction={
        uploadId
          ? {
              label: t("import.new"),
              disabled: blocked,
              onClick: () => setUploadId(undefined),
            }
          : undefined
      }
      feedback={
        <>
          <SubmissionFeedback submission={submission} locale={locale} t={t} />
          <DialogNotice state={state} t={t} />
        </>
      }
    >
      <ImportField
        label={t("import.file")}
        hint={
          selection.kind === "hashing" ? t("import.hashing") : t("import.help")
        }
        error={selection.kind === "rejected" ? selection.error : undefined}
        labels={importLabels(t)}
        accept={ACCEPTED_FILES}
        locale={locale}
        disabled={blocked}
        value={selection.file}
        onValueChange={(file) => void choose(file)}
      />
      <FormRow>
        <FormField
          label={t("author.title")}
          error={sent && !title.trim() ? t("author.titleRequired") : undefined}
        >
          <Input
            value={title}
            required
            disabled={blocked}
            onChange={(event) => setTitle(event.target.value)}
          />
        </FormField>
        <FormField label={t("author.format")}>
          <Select
            disabled={blocked}
            value={format}
            onValueChange={(value) => setFormat(formatSchema.parse(value))}
            options={FORMATS.map((value) => ({
              value,
              label: t(`format.${value}`),
            }))}
          />
        </FormField>
      </FormRow>
      {selected && !transferring && (
        <Callout kind="note">
          {t("import.resuming", {
            id: selected.id.slice(0, 12),
            received: formatBytes(locale, Number(selected.received)),
          })}
        </Callout>
      )}
      <ProvenanceEditor
        value={provenance}
        change={setProvenance}
        disabled={blocked}
        t={t}
      />
      {state.uploads?.error !== undefined && (
        <Notice
          status="warning"
          action={{
            label: t("common.retry"),
            onClick: () => void state.refreshUploads(),
          }}
        >
          {failureText(state.uploads.error, t)}
        </Notice>
      )}
      {uploads.length > 0 && (
        <RecordGroup aria-label={t("import.staged")}>
          <Metadata>{t("import.stagedHelp")}</Metadata>
          {uploads.map((upload) => (
            <RecordGroup key={upload.id}>
              <Facts
                values={[
                  [t("import.stagedId"), upload.id],
                  [t("file.hash"), upload.sha256],
                ]}
              />
              {(!transferring || uploadId !== upload.id) && (
                <TransferProgress
                  received={Number(upload.received)}
                  total={Number(upload.size)}
                  locale={locale}
                  label={t("transfer.bytes")}
                  formatAmount={(values) => t("transfer.progress", values)}
                />
              )}
              <Toolbar label={t("import.stagedActions")}>
                <Button
                  disabled={blocked}
                  aria-pressed={uploadId === upload.id}
                  onClick={() => {
                    setUploadId(upload.id);
                    setSubmission({ kind: "idle" });
                  }}
                  variant="ghost"
                >
                  {t("import.select")}
                </Button>
                <Button
                  disabled={
                    transferring ||
                    state.commands.some(
                      (command) => command.method === METHODS.discard,
                    )
                  }
                  onClick={() => {
                    const captured = upload.id;
                    void state.run(
                      METHODS.discard,
                      { uploadId: captured },
                      () =>
                        setUploadId((current) =>
                          current === captured ? undefined : current,
                        ),
                    );
                  }}
                  variant="ghost"
                >
                  {t("import.discard")}
                </Button>
              </Toolbar>
            </RecordGroup>
          ))}
        </RecordGroup>
      )}
    </FormDialog>
  );
}
