import { z } from "zod";
import { FIELD_LIMITS, LIMITS } from "./limits";

/** Who recorded a review or a comment: the original invocation, not a name. */
export const authorSchema = z.strictObject({
  origin: z.enum(["human", "model", "automatic"]),
  invocationId: z.string(),
});
export type Author = z.infer<typeof authorSchema>;

const hash = z.string().regex(/^[a-f0-9]{64}$/);
export const checkSchema = z.strictObject({
  code: z.string().min(1).max(100),
  severity: z.enum(["info", "warning", "error"]),
  message: z.string().min(1).max(4096),
  location: z.string().max(1024).optional(),
});
export const ENGINE_SETTINGS = {
  office: "FLAME_DELIVERABLES_OFFICE",
  pdfinfo: "FLAME_DELIVERABLES_PDFINFO",
  pdftoppm: "FLAME_DELIVERABLES_PDFTOPPM",
  pdftotext: "FLAME_DELIVERABLES_PDFTOTEXT",
  tesseract: "FLAME_DELIVERABLES_TESSERACT",
};
export const PDF_PREVIEW_TOOLS = ["pdfinfo", "pdftoppm"] as const;
export const OFFICE_PREVIEW_TOOLS = ["office", ...PDF_PREVIEW_TOOLS] as const;

export const engineCatalogSchema = z.strictObject({
  platform: z.string(),
  configured: z.boolean(),
  configuration: z.record(z.string(), z.string()),
  limitations: z.array(z.string()),
});
const engineSchema = z.strictObject({ name: z.string(), version: z.string() });
export const renderReportSchema = z.strictObject({
  sourceRevision: hash,
  sourceSha256: hash,
  pdfSha256: hash,
  platform: z.string(),
  engines: z.array(engineSchema),
  pages: z
    .array(
      z.strictObject({
        number: z.number().int().min(1),
        assetId: hash,
        sha256: hash,
      }),
    )
    .max(LIMITS.renderPages),
  checks: z.array(checkSchema).max(1000),
  extractedText: z.string().max(LIMITS.renderTextBytes),
  fontStatus: z.literal("unverified"),
});
export const reviewReportSchema = z.strictObject({
  sourceRevision: hash,
  sourceSha256: hash,
  renderId: hash,
  pages: z
    .array(z.number().int().min(1).max(LIMITS.renderPages))
    .min(1)
    .max(LIMITS.renderPages),
  verdict: z.enum(["accepted", "changes_requested"]),
  notes: z.string().min(1).max(FIELD_LIMITS.reviewNotes),
  reviewer: authorSchema,
});
const copySchema = z.strictObject({
  copiedDocument: hash,
  copiedRevision: hash,
});
const recalculationSchema = z.strictObject({
  platform: z.string(),
  engines: z.array(engineSchema),
  recalculation: z.string(),
  externalLinks: z.literal("disabled"),
  checks: z.array(checkSchema),
});
const workbookTransferSchema = z.strictObject({
  sourceWorkbook: z.strictObject({
    id: hash,
    revision: hash,
    sha256: hash,
    title: z.string(),
  }),
  cells: z.array(z.strictObject({ from: z.string(), to: z.string() })),
});
/**
 * Where the content of a revision comes from when its author did not write it.
 */
export const processingSchema = z.union([
  copySchema,
  recalculationSchema,
  workbookTransferSchema,
]);
export type Check = z.infer<typeof checkSchema>;
export type Recalculation = z.infer<typeof recalculationSchema>;
export type WorkbookTransfer = z.infer<typeof workbookTransferSchema>;
export type Processing = z.infer<typeof processingSchema>;
export type RenderReport = z.infer<typeof renderReportSchema>;
export type EngineCatalog = z.infer<typeof engineCatalogSchema>;

export interface EngineRenderReport {
  platform: string;
  engines: Array<z.infer<typeof engineSchema>>;
  pages: Array<{ number: number; filename: string }>;
  checks: Check[];
  extractedText: string;
  fontStatus: "unverified";
}
