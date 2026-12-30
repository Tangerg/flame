import type { Translate } from "@flame/component-sdk";
import {
  formatCatalogSchema,
  inspectionSchema,
  type Inspection,
} from "../contracts/content";
import {
  ENGINE_SETTINGS,
  OFFICE_PREVIEW_TOOLS,
  PDF_PREVIEW_TOOLS,
  engineCatalogSchema,
  type EngineCatalog,
} from "../contracts/evidence";
import type { METHODS } from "../contracts/methods";
import type { MethodOutputs } from "./methods.generated";
import type { DocumentRead } from "./types";

export function readCatalog(value?: MethodOutputs[typeof METHODS.catalog]) {
  if (!value) return {};
  try {
    return {
      catalog: {
        ...formatCatalogSchema.parse(JSON.parse(value.formatsJSON)),
        engines: engineCatalogSchema.parse(JSON.parse(value.enginesJSON)),
      },
    };
  } catch (error) {
    return { error };
  }
}

export function previewSetup(
  engines: EngineCatalog | undefined,
  pdf: boolean,
  locale: string,
  t: Translate,
) {
  const required = pdf ? PDF_PREVIEW_TOOLS : OFFICE_PREVIEW_TOOLS;
  const missing = required.filter(
    (name) => !engines?.configuration[ENGINE_SETTINGS[name]],
  );
  if (!missing.length) return t("preview.checkPaths");
  const tools = new Intl.ListFormat(locale).format(
    missing.map((name) => (name === "office" ? "LibreOffice" : name)),
  );
  return t(pdf ? "preview.setupPdf" : "preview.setupOffice", { tools });
}

export function inspectRevision(document: DocumentRead | undefined): {
  value?: Inspection;
  error?: unknown;
} {
  if (!document) return {};
  try {
    const value = inspectionSchema.parse(JSON.parse(document.inspectionJSON));
    if (value.format !== document.revision.format) {
      throw new Error(
        "deliverables: inspection format differs from its native revision",
      );
    }
    return { value };
  } catch (error) {
    return { error };
  }
}
