import { z } from "zod";
import { FIELD_LIMITS } from "./limits";
import type { MethodOutputs } from "./analysis.generated";

export const salesDependency = "sales-analysis";
export const readSalesResult = "flame.analysis/read-sales-result.v1";
export type SalesResult = MethodOutputs[typeof readSalesResult]["result"];

const native = z.string().regex(/^[a-f0-9]{64}$/u);
export const salesReference = z.strictObject({
  installationId: z.string().min(1).max(256),
  project: z.string().min(1).max(256),
  resultId: z.string().min(1).max(128),
});
export const salesBasis = salesReference.extend({
  datasetId: z.string().min(1).max(128),
});
export type SalesBasis = z.infer<typeof salesBasis>;
export const salesProcessing = z.object({
  salesAnalysis: salesBasis,
  salesTextBase: native.optional(),
});
const sourcePrefix = "flame:analysis/";

export function salesSourceURI(source: z.infer<typeof salesReference>): string {
  return (
    sourcePrefix +
    [source.installationId, source.project, source.resultId]
      .map(encodeURIComponent)
      .join("/")
  );
}

export function salesSourceFromURI(uri: string) {
  if (!uri.startsWith(sourcePrefix)) return;
  try {
    const [installationId, project, resultId, extra] = uri
      .slice(sourcePrefix.length)
      .split("/")
      .map(decodeURIComponent);
    if (extra !== undefined) return;
    return salesReference.safeParse({ installationId, project, resultId }).data;
  } catch (error) {
    if (!(error instanceof URIError)) throw error;
  }
}
const shared = {
  source: salesReference,
  format: z.enum(["docx", "xlsx"]),
};
export const publishSales = z.union([
  z.strictObject({
    ...shared,
    title: z.string().trim().min(1).max(FIELD_LIMITS.title),
  }),
  z.strictObject({
    ...shared,
    update: z.strictObject({ id: native, expectedRevision: native }),
  }),
]);
export type SalesPublication = z.infer<typeof publishSales>;
