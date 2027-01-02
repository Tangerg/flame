import { useState } from "react";
import {
  failureText,
  importLabels,
  type Translate,
} from "@flame/component-sdk";
import {
  FormDialog,
  type FormDialogProps,
  FormField,
  formatBytes,
  ImportField,
  Input,
  Notice,
} from "@flame/ui";
import { emptyProvenance, FORMATS, formatSchema } from "../contracts/content";
import { FIELD_LIMITS, LIMITS } from "../contracts/limits";
import { METHODS } from "../contracts/methods";
import { DialogNotice, type DialogNoticeState } from "./notices";
import { cleanProvenance, ProvenanceEditor } from "./provenance";
import { boundedInteger, encodeChunk, sha256 } from "./transfer";
import type { Provenance, Revision } from "./types";
import type { DeliverablesState } from "./useDeliverables";

type ImportState = DialogNoticeState &
  Pick<
    DeliverablesState,
    "blocked" | "dismissError" | "run" | "selectRevision" | "signal"
  >;

const ACCEPTED_FILES = FORMATS.map((format) => `.${format}`).join(",");

const formatOf = (file: File) =>
  formatSchema.parse(file.name.split(".").at(-1)?.toLowerCase());

const titleOf = (file: File) =>
  (file.name.replace(/\.[^.]+$/u, "") || file.name).slice(
    0,
    FIELD_LIMITS.title,
  );

function sizeProblem(file: File, locale: string, t: Translate) {
  if (!file.size) return t("import.empty");
  if (file.size > LIMITS.fileBytes) {
    return t("import.limit", {
      maximum: formatBytes(locale, LIMITS.fileBytes),
    });
  }
  return undefined;
}

interface Import {
  file: File;
  title: string;
  provenance: Provenance;
}

// Ends early where one of its commands did not run: the page tells why.
async function importFile(
  state: ImportState,
  { file, title, provenance }: Import,
  on: { received(bytes: number): void; imported(revision: Revision): void },
) {
  const bytes = new Uint8Array(await file.arrayBuffer());
  const digest = await sha256(bytes);
  let upload = await state.run(METHODS.upload, {
    size: bytes.length,
    sha256: digest,
  });
  while (upload) {
    const offset = boundedInteger(upload.received, bytes.length);
    on.received(offset);
    if (offset === bytes.length) {
      await state.run(
        METHODS.import,
        { title, format: formatOf(file), uploadId: upload.id, provenance },
        on.imported,
      );
      return;
    }
    const part = bytes.subarray(offset, offset + LIMITS.chunkBytes);
    upload = await state.run(METHODS.append, {
      uploadId: upload.id,
      offset,
      base64: encodeChunk(part),
    });
  }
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
  const [file, setFile] = useState<File>();
  const [title, setTitle] = useState<string>();
  const [provenance, setProvenance] = useState(emptyProvenance);
  const [sending, setSending] = useState<{ received?: number }>();
  const [failure, setFailure] = useState<unknown>();
  const name = file && titleOf(file);
  const problem = file && sizeProblem(file, locale, t);
  const blocked = state.blocked || sending !== undefined;

  function choose(next: File | undefined) {
    setFile(next);
    setFailure(undefined);
    state.dismissError();
  }

  async function submit() {
    if (blocked || !file || !name || problem) return;
    const shown = state.selection;
    setFailure(undefined);
    setSending({});
    const captured = {
      file,
      title: title?.trim() || name,
      provenance: cleanProvenance(provenance),
    };
    try {
      await importFile(state, captured, {
        received: (received) => setSending({ received }),
        imported: (revision) => {
          onClose();
          state.selectRevision(revision, shown);
        },
      });
    } catch (cause) {
      setFailure(cause);
    }
    setSending(undefined);
  }

  return (
    <FormDialog
      open
      resumeOnShow
      finalFocus={finalFocus}
      title={t("import.actions")}
      size="lg"
      submitLabel={t("import.submit")}
      cancelLabel={t("common.cancel")}
      onSubmit={() => void submit()}
      onClose={onClose}
      disabled={blocked || !file || problem !== undefined}
      isPending={sending !== undefined}
      feedback={
        <>
          {failure !== undefined && (
            <Notice status="danger">
              {/* The file was moved, or may not be read. */}
              {failure instanceof DOMException
                ? t("import.missing")
                : failureText(failure, t)}
            </Notice>
          )}
          <DialogNotice state={state} t={t} />
        </>
      }
    >
      <ImportField
        label={t("import.file")}
        hint={
          file && sending?.received !== undefined
            ? t("transfer.progress", {
                received: formatBytes(locale, sending.received),
                total: formatBytes(locale, file.size),
              })
            : t("import.help")
        }
        error={problem}
        labels={importLabels(t)}
        accept={ACCEPTED_FILES}
        locale={locale}
        disabled={blocked}
        value={file}
        onValueChange={choose}
      />
      <FormField label={t("author.title")}>
        <Input
          value={title ?? name ?? ""}
          placeholder={name}
          disabled={blocked}
          onChange={(event) => setTitle(event.target.value)}
        />
      </FormField>
      <ProvenanceEditor
        value={provenance}
        change={setProvenance}
        disabled={blocked}
        t={t}
      />
    </FormDialog>
  );
}
