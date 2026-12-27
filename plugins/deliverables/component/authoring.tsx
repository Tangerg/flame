import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import { parseJSON, projectNumbers } from "@frame/sdk/json";
import {
  Button,
  FormDialog,
  type FormDialogProps,
  FormField,
  FormRow,
  RecordGroup,
  Select,
  TextArea,
  Toolbar,
  vocab,
  Input,
} from "@flame/ui";
import {
  documentContentSchema,
  emptyProvenance,
  workbookContentSchema,
  presentationContentSchema,
  OFFICE_FORMATS,
  officeFormatSchema,
  type FormatCatalog,
  type OfficeFormat,
  type PresentationContent,
} from "../contracts/content";
import { LIMITS } from "../contracts/limits";
import { METHODS } from "../contracts/methods";
import { DialogNotice } from "./notices";
import type { DeliverablesState } from "./useDeliverables";
import { type AuthoringState, cell, columnName } from "./authoringItems";
import { ProvenanceEditor, Source, cleanProvenance } from "./provenance";

const creationSchemas = {
  docx: documentContentSchema,
  xlsx: workbookContentSchema,
  pptx: presentationContentSchema,
};

// Guided authoring fills a format's layout; advanced authoring takes raw content JSON.
const AUTHORING_MODES = ["guided", "advanced"] as const;
type AuthoringMode = (typeof AUTHORING_MODES)[number];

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

function guidedContent(
  format: OfficeFormat,
  title: string,
  body: string,
  sheet: string,
): unknown {
  if (format === "docx")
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
  if (format === "xlsx")
    return {
      title,
      sheets: [
        {
          name: sheet,
          freezeRows: 1,
          cells: body.split(/\r?\n/u).flatMap((row, rowIndex) =>
            row.split("\t").map((text, column) => ({
              address: `${columnName(column)}${rowIndex + 1}`,
              value: cell(text),
              ...(rowIndex === 0 ? { style: { bold: true } } : {}),
            })),
          ),
        },
      ],
    };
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
  catalog,
  t,
}: {
  state: AuthoringState & Pick<DeliverablesState, "commands" | "notice">;
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  catalog?: FormatCatalog;
  t: Translate;
}) {
  const [title, setTitle] = useState("");
  const [format, setFormat] = useState<OfficeFormat>("docx");
  const [mode, setMode] = useState<AuthoringMode>("guided");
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
  const entry = catalog?.formats.find((item) => item.format === format);
  const json = jsonDrafts[format] ?? entry?.exampleJSON ?? "{}";
  const busy = state.blocked;
  const pages = format === "pptx" ? slidePages(bodies.pptx).length : undefined;
  const empty = pages === undefined ? !bodies[format].trim() : pages === 0;

  async function submit() {
    if (busy) return;
    setError(undefined);
    setSent(true);
    if (
      !title.trim() ||
      (mode === "guided" && (empty || (format === "xlsx" && !sheet.trim())))
    )
      return;
    const selection = state.selection;
    try {
      const content =
        mode === "guided"
          ? guidedContent(format, title, bodies[format], sheet)
          : projectNumbers(parseJSON(json));
      const parsed = creationSchemas[format].safeParse(content);
      if (!parsed.success)
        throw new Error(
          parsed.error.issues
            .map((issue) => `${issue.path.join(".")}: ${issue.message}`)
            .join("\n"),
        );
      const contentJSON = JSON.stringify(parsed.data);
      if (new TextEncoder().encode(contentJSON).length > LIMITS.inputBytes)
        throw new Error(t("author.tooLarge"));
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
      <Select
        aria-label={t("author.mode")}
        disabled={busy}
        value={mode}
        onValueChange={(value) => {
          setMode(value);
          setSent(false);
          setError(undefined);
        }}
        options={AUTHORING_MODES.map((value) => ({
          value,
          label: t(`author.${value}`),
        }))}
      />
      {mode === "guided" ? (
        <RecordGroup>
          {format === "xlsx" && (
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
          <FormField
            label={t(`author.body.${format}`)}
            hint={
              pages === undefined
                ? t(`author.help.${format}`)
                : slideHint(t, pages)
            }
            error={sent && empty ? t("author.bodyRequired") : error}
          >
            <TextArea
              value={bodies[format]}
              autoCorrect={format === "docx" ? undefined : "off"}
              disabled={busy}
              rows={10}
              required
              onChange={(event) => {
                setError(undefined);
                setBodies({ ...bodies, [format]: event.target.value });
              }}
            />
          </FormField>
        </RecordGroup>
      ) : (
        <RecordGroup>
          <FormField
            label={t("author.content")}
            hint={t("author.advancedHelp")}
            error={error}
          >
            <TextArea
              rows={16}
              value={json}
              disabled={busy}
              onChange={(event) => {
                setError(undefined);
                setJSONDrafts({ ...jsonDrafts, [format]: event.target.value });
              }}
              spellCheck={false}
              autoCorrect="off"
              autoCapitalize="none"
              {...stylex.props(vocab.mono)}
            />
          </FormField>
          <Toolbar label={t("author.examples")}>
            <Button
              disabled={busy || !entry?.exampleJSON}
              onClick={() =>
                setJSONDrafts({ ...jsonDrafts, [format]: entry?.exampleJSON })
              }
              variant="ghost"
            >
              {t("author.loadExample")}
            </Button>
            <Button
              disabled={busy}
              onClick={() => {
                try {
                  setJSONDrafts({
                    ...jsonDrafts,
                    [format]: JSON.stringify(
                      guidedContent(format, title, bodies[format], sheet),
                      null,
                      2,
                    ),
                  });
                  setError(undefined);
                } catch (cause) {
                  setError(failureText(cause, t));
                }
              }}
              variant="ghost"
            >
              {t("author.fromGuided")}
            </Button>
          </Toolbar>
          {entry?.createSchemaJSON && (
            <Source label={t("author.schema")} value={entry.createSchemaJSON} />
          )}
        </RecordGroup>
      )}
      <ProvenanceEditor
        value={provenance}
        change={setProvenance}
        disabled={busy}
        t={t}
      />
    </FormDialog>
  );
}
