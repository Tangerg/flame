import { z } from "zod/v4";
import { formatSchema } from "../contracts/content";

// The backend's model projection returns this revision summary.
export const revisionTools = ["create", "import", "copy", "edit", "recalculate", "restore"] as const;
const id = z.string().regex(/^[a-f0-9]{64}$/u);
const producedSchema = z.object({
  value: z.object({
    id,
    documentId: id,
    operation: z.enum(revisionTools),
    format: formatSchema,
  }),
});

export function producedRevision(result: unknown) {
  // Recorded cards display the Runtime's typed result as JSON text.
  if (typeof result === "string") {
    try {
      result = JSON.parse(result);
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
      return undefined;
    }
  }
  const parsed = producedSchema.safeParse(result);
  return parsed.success ? parsed.data.value : undefined;
}
