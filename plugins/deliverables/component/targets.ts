import { z } from "zod/v4";

// What a deliverables link addresses. Without a revision it follows the head;
// the object is the identity the document's own editor uses: a slide or
// element, a cell or range such as "sheet!A1:C4", or a block.
const id = z.string().regex(/^[a-f0-9]{64}$/u);
const renderTarget = z.strictObject({
  id,
  page: z.number().int().positive(),
});
export type RenderTarget = z.infer<typeof renderTarget>;
const targetSchema = z.strictObject({
  document: id,
  revision: id.optional(),
  object: z.string().min(1).max(2048).optional(),
  render: renderTarget.optional(),
});
export type ViewTarget = z.infer<typeof targetSchema>;

export const DELIVERABLES_VIEW = "deliverables";

export const encodeTarget = (target: ViewTarget): string =>
  JSON.stringify(target);

/** A link is user input: anything else is not a target of this view. */
export function parseTarget(value: string): ViewTarget | undefined {
  try {
    return targetSchema.parse(JSON.parse(value));
  } catch {
    return undefined;
  }
}

export type Focus = { readonly object?: string; readonly revision: string };
