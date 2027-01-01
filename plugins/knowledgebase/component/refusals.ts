import {
  failureText,
  OperationFailure,
  settingsAction,
  type Remedy,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";

const REFUSED: Readonly<Record<string, string>> = {
  capacity: "refused.full",
  conflict: "refused.changed",
  embedding_failed: "refused.embedding",
  embedding_space_changed: "refused.index",
  model_role_unconfigured: "refused.noModel",
  not_found: "refused.missing",
  pdf_project: "refused.pdf",
  pdf_text_required: "refused.pdfText",
  pdf_text_truncated: "refused.pdfCut",
  retired_document: "refused.missing",
  revision_conflict: "refused.changed",
};

export const refusalCode = (error: unknown) =>
  error instanceof OperationFailure ? error.code : undefined;

export function refusalText(error: unknown, t: Translate): string {
  const key = REFUSED[refusalCode(error) ?? ""];
  return key ? t(key) : failureText(error, t);
}

/** The embedding model is chosen with the model providers. */
export const refusalRemedy =
  (context: WorkbenchContext, t: Translate): Remedy =>
  (error) =>
    refusalCode(error) === "model_role_unconfigured"
      ? settingsAction(context, "model-providers", t)
      : undefined;
