import { z } from "zod";

const contentId = z.string().regex(/^[a-f0-9]{64}$/u);
const reference = z
  .strictObject({
    installationId: z.string().min(1).max(256),
    id: contentId,
    revision: contentId,
    render: contentId.optional(),
    title: z.string().trim().min(1),
  })
  .transform(({ title, render, ...artifact }) => ({ title, render, artifact }));

/**
 * What Deliverables copies for one version of a document. A PDF also names the
 * rendering its text is taken from.
 */
export type DocumentReference = z.infer<typeof reference>;

export function parseDocument(text: string): DocumentReference | undefined {
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
  }
  return reference.safeParse(value).data;
}
