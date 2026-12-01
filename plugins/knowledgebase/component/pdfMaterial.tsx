import { useState } from "react";
import { projectNumber } from "@frame/sdk/json";
import {
  failureText,
  type ComponentContext,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  FormActions,
  FormField,
  Metadata,
  TextArea,
} from "@flame/ui";
import { z } from "zod";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import type { readMaterial } from "./operations";

export const importPDF = "flame.knowledgebase/import-pdf.v1";
export const correctPDF = "flame.knowledgebase/correct-pdf-page.v1";
export const researchArtifacts = "research-artifacts";
type Source = MethodInputs[typeof importPDF]["source"];
type Document = MethodOutputs[typeof readMaterial];

const nativeID = z.string().regex(/^[a-f0-9]{64}$/u);
const sourceSchema = z.strictObject({
  installationId: z.string().min(1).max(256),
  id: nativeID,
  revision: nativeID,
  render: nativeID,
});

export function PDFImport({
  disabled,
  replace,
  t,
  onImport,
}: {
  disabled: boolean;
  replace: boolean;
  t: Translate;
  onImport: (source: Source, replace: boolean) => void;
}) {
  const [reference, setReference] = useState("");
  const [invalid, setInvalid] = useState(false);
  function submit(replace: boolean) {
    let value: unknown;
    try {
      value = JSON.parse(reference);
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
      setInvalid(true);
      return;
    }
    const source = sourceSchema.safeParse(value);
    if (!source.success) {
      setInvalid(true);
      return;
    }
    onImport(source.data, replace);
  }
  return (
    <Disclosure title={t("pdfImport")}>
      <FormField label={t("pdfReference")}>
        <TextArea
          value={reference}
          rows={3}
          disabled={disabled}
          aria-invalid={invalid || undefined}
          onChange={(event) => {
            setReference(event.target.value);
            setInvalid(false);
          }}
        />
      </FormField>
      {invalid && <Metadata role="alert">{t("pdfInvalidReference")}</Metadata>}
      <FormActions label={t("materials")}>
        <Button
          disabled={disabled || !reference.trim()}
          onClick={() => submit(false)}
        >
          {t("import")}
        </Button>
        {replace && (
          <Button
            disabled={disabled || !reference.trim()}
            onClick={() => submit(true)}
          >
            {t("replace")}
          </Button>
        )}
      </FormActions>
    </Disclosure>
  );
}

export function PDFPageActions({
  context,
  project,
  document,
  page,
  disabled,
  t,
  onSave,
  onError,
}: {
  context: ComponentContext;
  project: string;
  document: Document;
  page: number;
  disabled: boolean;
  t: Translate;
  onSave: (text: string) => void;
  onError: (error: string | undefined) => void;
}) {
  const [text, setText] = useState(document.text);
  const original = document.document.pdf;
  if (!original || document.document.project !== project) return null;
  const open = context.views?.openRelated;
  const hasGap = original.gaps?.some((value) => projectNumber(value) === page);
  return (
    <>
      {open && (
        <Button
          onClick={(event) => {
            void open(
              researchArtifacts,
              original.installationId,
              "deliverables",
              JSON.stringify({
                document: original.id,
                revision: original.revision,
                render: { id: original.render, page },
              }),
              event.currentTarget,
            ).catch((cause) => onError(failureText(cause)));
          }}
        >
          {t("pdfOriginalPage")}
        </Button>
      )}
      {hasGap && <Metadata>{t("pdfExtractionGap")}</Metadata>}
      <Disclosure title={t("pdfCorrectPage")}>
        <FormField label={t("pdfPageText")}>
          <TextArea
            value={text}
            rows={8}
            disabled={disabled}
            onChange={(event) => setText(event.target.value)}
          />
        </FormField>
        <Button
          disabled={disabled || text === document.text}
          onClick={() => onSave(text)}
        >
          {t("pdfSaveCorrection")}
        </Button>
      </Disclosure>
    </>
  );
}
