import { useMemo } from "react";
import { useKeptRecords } from "@flame/component-sdk";
import { z } from "zod/v4";
import {
  adoptedEditSchema,
  editorEditSchemas,
  STAGED_OPERATIONS,
  type DraftFormat,
  type DraftOperation,
  type EditorOperation,
} from "../contracts/content";
import type { DocumentRead } from "./types";
import type { Draft, DraftUpdate } from "./live-draft";

function draftOrAbsent<Edit>(
  draft: Draft<Edit> | undefined,
): Draft<Edit> | undefined {
  return draft?.operations.length || draft?.undo.some((edits) => edits.length)
    ? draft
    : undefined;
}

function draftParser<Format extends DraftFormat>(format: Format) {
  const operation = editorEditSchemas[format].shape.operations.element;
  const revision = z.string().regex(/^[a-f0-9]{64}$/u);
  const schema: z.ZodType<Draft<EditorOperation>> = z.strictObject({
    base: revision,
    operations: z.array(operation),
    undo: z.array(z.array(operation)),
    origins: z
      .array(adoptedEditSchema.extend({ step: z.number().int().nonnegative() }))
      .optional(),
    review: z
      .strictObject({
        head: revision,
        choices: z.record(
          z.string().regex(/^\d+$/u),
          z.enum(["mine", "theirs"]),
        ),
      })
      .optional(),
  });
  const allowed: readonly string[] = STAGED_OPERATIONS[format];
  const staged = (
    edits: EditorOperation[],
  ): edits is DraftOperation<Format>[] =>
    edits.every((edit) => allowed.includes(edit.type));
  return (value: unknown) => {
    const parsed = schema.safeParse(value);
    if (!parsed.success) return;
    const { base, operations, undo, origins, review } = parsed.data;
    return staged(operations) && undo.every(staged)
      ? draftOrAbsent({ base, operations, undo, origins, review })
      : undefined;
  };
}

export function useDocumentDraft<Format extends DraftFormat>(
  installation: string,
  format: Format,
  document: DocumentRead | undefined,
) {
  const parse = useMemo(() => draftParser(format), [format]);
  const store = useKeptRecords(
    `flame.deliverables.draft.${format}.${installation}.`,
    parse,
  );
  const id =
    document?.revision.format === format ? document.document.id : undefined;
  const snapshot = id ? store.get(id) : undefined;
  return {
    store,
    issue: snapshot?.issue,
    editor: {
      draft: snapshot?.value,
      onDraft: (update: DraftUpdate<DraftOperation<Format>>) => {
        if (id !== undefined) {
          store.update(id, (current) => draftOrAbsent(update(current)));
        }
      },
    },
  };
}
