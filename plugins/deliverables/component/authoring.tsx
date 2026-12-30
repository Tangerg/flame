import { useState } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import { parseJSON, projectNumbers } from "@frame/sdk/json";
import {
  cellAddress,
  FormDialog,
  type FormDialogProps,
  FormField,
  FormRow,
  RecordGroup,
  Select,
  TextArea,
  ToggleButton,
  Input,
} from "@flame/ui";
import {
  documentContentSchema,
  emptyProvenance,
  workbookContentSchema,
  presentationContentSchema,
  OFFICE_FORMATS,
  officeFormatSchema,
  type OfficeFormat,
  type PresentationContent,
} from "../contracts/content";
import { LIMITS } from "../contracts/limits";
import { METHODS } from "../contracts/methods";
import { DialogNotice, type DialogNoticeState } from "./notices";
import type { AuthoringState } from "./authoringItems";
import { ProvenanceEditor, Source, cleanProvenance } from "./provenance";
import { parseEntry } from "./sheets-draft";

const creationSchemas = {
  docx: documentContentSchema,
  xlsx: workbookContentSchema,
  pptx: presentationContentSchema,
};

function slidePages(body: string) {
  return body
    .split(/^[^\S\n]*(?:---|—)[^\S\n]*$/mu)
    .filter((text) => text.trim());
}

function slideHint(t: Translate, pages: number) {
  const [before, after] = t("author.help.pptx").split("---");
  return (
    <>
      {before}
      <span style={{ whiteSpace: "nowrap" }}>---</span>
      {after}{" "}
      <span aria-live="polite" style={{ whiteSpace: "nowrap" }}>
        {t("author.slideCount", { count: pages })}
      </span>
    </>
  );
}

const indented = (json: string) => JSON.stringify(JSON.parse(json), null, 2);

/** The document that plain text describes. */
function writtenContent(
  format: OfficeFormat,
  title: string,
  body: string,
  sheet: string,
): unknown {
  if (format === "docx") {
    return {
      title,
      pageNumbers: true,
      blocks: [
        { type: "paragraph", heading: 1, runs: [{ text: title }] },
        ...body
          .split(/\n\s*\n/u)
          .filter((text) => text.trim())
          .map((text) => ({ type: "paragraph", runs: [{ text }] })),
      ],
    };
  }
  if (format === "xlsx") {
    return {
      title,
      sheets: [
        {
          name: sheet,
          freezeRows: 1,
          cells: body.split(/\r?\n/u).flatMap((row, rowIndex) =>
            row.split("\t").map((text, column) => ({
              address: cellAddress({ column: column + 1, row: rowIndex + 1 }),
              value: parseEntry(text),
              ...(rowIndex === 0 ? { style: { bold: true } } : {}),
            })),
          ),
        },
      ],
    };
  }
  const slides: PresentationContent["slides"] = slidePages(body).map(
    (source) => {
      const [heading = "", ...lines] = source.trim().split("\n");
      return {
        title: heading,
        elements: [
          {
            type: "text",
            x: 0.7,
            y: 0.5,
            width: 11.9,
            height: 0.9,
            text: heading,
            fontSize: 30,
            bold: true,
          },
          {
            type: "text",
            x: 0.8,
            y: 1.7,
            width: 11.7,
            height: 4.8,
            text: lines.join("\n"),
            fontSize: 22,
          },
        ],
      };
    },
  );
  return { title, layout: "wide", slides };
}

export function CreateForm({
  state,
  finalFocus,
  onClose,
  t,
}: {
  state: AuthoringState & DialogNoticeState;
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  t: Translate;
}) {
  const [title, setTitle] = useState("");
  const [format, setFormat] = useState<OfficeFormat>("docx");
  const [inJSON, setInJSON] = useState(false);
  const [bodies, setBodies] = useState<Record<OfficeFormat, string>>({
    docx: "",
    xlsx: "",
    pptx: "",
  });
  const [jsonDrafts, setJSONDrafts] = useState<
    Partial<Record<OfficeFormat, string>>
  >({});
  const [sheet, setSheet] = useState("Sheet1");
  const [provenance, setProvenance] = useState(emptyProvenance);
  const [error, setError] = useState<string>();
  const [sent, setSent] = useState(false);
  const entry = state.catalog?.formats.find((item) => item.format === format);
  const busy = state.blocked;
  const pages = format === "pptx" ? slidePages(bodies.pptx).length : undefined;
  const empty = pages === undefined ? !bodies[format].trim() : pages === 0;
  const written = () => writtenContent(format, title, bodies[format], sheet);
  // Until the JSON is edited it says what the text does.
  const json = () =>
    jsonDrafts[format] ??
    (empty && entry?.exampleJSON
      ? indented(entry.exampleJSON)
      : JSON.stringify(written(), null, 2));

  async function submit() {
    if (busy) return;
    setError(undefined);
    setSent(true);
    if (
      !title.trim() ||
      (!inJSON && (empty || (format === "xlsx" && !sheet.trim())))
    ) {
      return;
    }
    const selection = state.selection;
    try {
      const content = inJSON ? projectNumbers(parseJSON(json())) : written();
      const parsed = creationSchemas[format].safeParse(content);
      if (!parsed.success) {
        throw new Error(
          parsed.error.issues
            .map((issue) => `${issue.path.join(".")}: ${issue.message}`)
            .join("\n"),
        );
      }
      const contentJSON = JSON.stringify(parsed.data);
      if (new TextEncoder().encode(contentJSON).length > LIMITS.inputBytes) {
        throw new Error(t("author.tooLarge"));
      }
      await state.run(
        METHODS.create,
        {
          title: title.trim(),
          format,
          contentJSON,
          provenance: cleanProvenance(provenance),
        },
        (revision) => {
          onClose();
          state.selectRevision(revision, selection);
        },
      );
    } catch (cause) {
      if (!state.signal.aborted) setError(failureText(cause, t));
    }
  }

  return (
    <FormDialog
      open
      resumeOnShow
      finalFocus={finalFocus}
      title={t("author.actions")}
      size="lg"
      submitLabel={t("author.create")}
      cancelLabel={t("common.cancel")}
      onSubmit={() => void submit()}
      onClose={onClose}
      disabled={busy || !entry}
      isPending={state.commands.some(
        (command) =>
          command.method === METHODS.create && command.state === "active",
      )}
      feedback={<DialogNotice state={state} t={t} />}
    >
      <FormRow>
        <FormField
          label={t("author.title")}
          error={sent && !title.trim() ? t("author.titleRequired") : undefined}
        >
          <Input
            value={title}
            required
            disabled={busy}
            onChange={(event) => setTitle(event.target.value)}
          />
        </FormField>
        <FormField label={t("author.format")}>
          <Select
            disabled={busy}
            value={format}
            onValueChange={(value) => {
              setFormat(officeFormatSchema.parse(value));
              setSent(false);
              setError(undefined);
            }}
            options={OFFICE_FORMATS.map((value) => ({
              value,
              label: t(`format.${value}`),
            }))}
          />
        </FormField>
      </FormRow>
      <RecordGroup>
        <FormField
          label={t(`author.body.${format}`)}
          hint={
            inJSON
              ? undefined
              : pages === undefined
                ? t(`author.help.${format}`)
                : slideHint(t, pages)
          }
          error={sent && empty && !inJSON ? t("author.bodyRequired") : error}
          action={
            <ToggleButton
              size="sm"
              variant="ghost"
              disabled={busy}
              pressed={inJSON}
              onPressedChange={(pressed) => {
                setInJSON(pressed);
                setSent(false);
                setError(undefined);
              }}
            >
              JSON
            </ToggleButton>
          }
        >
          <TextArea
            key={inJSON ? "json" : format}
            literal={inJSON}
            autoCorrect={format === "docx" ? undefined : "off"}
            disabled={busy}
            required={!inJSON}
            rows={12}
            // The JSON is far longer than its text and would make the dialog jump.
            style={inJSON ? { fieldSizing: "fixed" } : undefined}
            value={inJSON ? json() : bodies[format]}
            onChange={({ target: { value } }) => {
              setError(undefined);
              const change = { [format]: value };
              if (inJSON) {
                setJSONDrafts((drafts) => ({ ...drafts, ...change }));
              } else {
                setBodies((texts) => ({ ...texts, ...change }));
              }
            }}
          />
        </FormField>
        {format === "xlsx" && !inJSON && (
          <FormField
            label={t("author.sheet")}
            error={
              sent && !sheet.trim() ? t("author.sheetRequired") : undefined
            }
          >
            <Input
              value={sheet}
              disabled={busy}
              onChange={(event) => setSheet(event.target.value)}
            />
          </FormField>
        )}
        {inJSON && entry?.createSchemaJSON && (
          <Source
            label={t("author.schema")}
            value={indented(entry.createSchemaJSON)}
          />
        )}
      </RecordGroup>
      <ProvenanceEditor
        value={provenance}
        change={setProvenance}
        disabled={busy}
        t={t}
      />
    </FormDialog>
  );
}
