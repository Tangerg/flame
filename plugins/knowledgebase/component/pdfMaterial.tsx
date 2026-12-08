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
type PDFImportSelection = Pick<
  MethodInputs[typeof importPDF],
  "source" | "firstPageText"
>;
type Document = MethodOutputs[typeof readMaterial];
type PageCorrection = Pick<
  MethodInputs[typeof correctPDF],
  "expectedRevision" | "text"
>;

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
  onImport: (selection: PDFImportSelection, replace: boolean) => void;
}) {
  const [reference, setReference] = useState("");
  const [firstPageText, setFirstPageText] = useState("");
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
    onImport(
      {
        source: source.data,
        ...(firstPageText.trim() ? { firstPageText } : {}),
      },
      replace,
    );
  }
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("pdfImport")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <FormField label={t("pdfReference")}>
            <TextArea
              value={reference}
              rows={3}
              disabled={disabled}
              aria-invalid={invalid || undefined}
              onChange={(event) => {
                setReference(event.target.value);
                setFirstPageText("");
                setInvalid(false);
              }}
            />
          </FormField>
          {invalid && (
            <Metadata role="alert">{t("pdfInvalidReference")}</Metadata>
          )}
          <FormField label={t("pdfFirstPageText")}>
            <TextArea
              value={firstPageText}
              rows={4}
              disabled={disabled || !reference.trim()}
              onChange={(event) => setFirstPageText(event.target.value)}
            />
          </FormField>
          <FormActions label={t("materials")}>
            <Button
              disabled={disabled || !reference.trim()}
              onClick={() => submit(false)}
              variant="ghost"
            >
              {t("import")}
            </Button>
            {replace && (
              <Button
                disabled={disabled || !reference.trim()}
                onClick={() => submit(true)}
                variant="ghost"
              >
                {t("replace")}
              </Button>
            )}
          </FormActions>
        </Disclosure.Body>
      </Disclosure.Content>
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
  document: Document | undefined;
  page: number;
  disabled: boolean;
  t: Translate;
  onSave: (correction: PageCorrection, onCommitted: () => void) => void;
  onError: (error: string | undefined) => void;
}) {
  const [draft, setDraft] = useState<PageCorrection>();
  const original = document?.document.pdf;
  if (!original || document.document.project !== project) return null;
  const open = context.views?.openRelated;
  const hasGap = original.gaps?.some((value) => projectNumber(value) === page);
  const revision = document.document.revision;
  const conflicted =
    draft && String(draft.expectedRevision) !== String(revision);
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
          variant="ghost"
        >
          {t("pdfOriginalPage")}
        </Button>
      )}
      {hasGap && <Metadata>{t("pdfExtractionGap")}</Metadata>}
      <Disclosure defaultOpen={draft !== undefined}>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("pdfCorrectPage")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <FormField label={t("pdfPageText")}>
              <TextArea
                value={draft?.text ?? document.text}
                rows={8}
                disabled={disabled}
                onChange={(event) => {
                  const text = event.target.value;
                  setDraft((current) =>
                    text === document.text
                      ? undefined
                      : {
                          text,
                          expectedRevision:
                            current?.expectedRevision ?? revision,
                        },
                  );
                }}
              />
            </FormField>
            {conflicted ? (
              <>
                <p role="status">{t("pdfCorrectionConflict")}</p>
                <Button
                  disabled={disabled}
                  onClick={() => setDraft(undefined)}
                  variant="ghost"
                >
                  {t("pdfUseCurrentText")}
                </Button>
              </>
            ) : (
              <Button
                disabled={disabled || !draft}
                onClick={() => {
                  if (draft)
                    onSave(draft, () =>
                      setDraft((current) =>
                        current === draft ? undefined : current,
                      ),
                    );
                }}
                variant="ghost"
              >
                {t("pdfSaveCorrection")}
              </Button>
            )}
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </>
  );
}
