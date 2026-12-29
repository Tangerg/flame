import { z } from "zod/v4";
import { formatSchema } from "../contracts/content";
import { REVISION_OPERATIONS } from "../contracts/methods";

const id = z.string().regex(/^[a-f0-9]{64}$/u);
// The transcript retains the full reply, including the original documentId.
const producedSchema = z.object({
  value: z.object({
    id,
    documentId: id,
    operation: z.enum(REVISION_OPERATIONS),
    format: formatSchema,
  }),
});

/** A revision must come from a structured receipt produced by this installation. */
export function producedRevision(result: unknown) {
  const parsed = producedSchema.safeParse(result);
  return parsed.success ? parsed.data.value : undefined;
}
