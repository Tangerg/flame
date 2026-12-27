import { z } from "zod/v4";
import {
  adoptedEditSchema,
  editorEditSchemas,
  STAGED_OPERATIONS,
  type DraftFormat,
  type DraftOperation,
  type EditorOperation,
} from "../contracts/content";
import type { Draft, DraftUpdate } from "./live-draft";

type DraftCopy<Edit> = {
  draft: Draft<Edit> | undefined;
  stored: string | null | undefined;
  pending?: string | null;
};

type DraftObservation<Edit> = DraftCopy<Edit> & {
  problem?: "read" | "write" | "clear" | "changed";
};

function unavailable(error: unknown): boolean {
  return (
    error instanceof DOMException &&
    (error.name === "SecurityError" || error.name === "QuotaExceededError")
  );
}

function draftOrAbsent<Edit>(
  draft: Draft<Edit> | undefined,
): Draft<Edit> | undefined {
  return draft?.operations.length || draft?.undo.some((edits) => edits.length)
    ? draft
    : undefined;
}

export class DraftStore<Format extends DraftFormat> {
  readonly #prefix: string;
  readonly #format: Format;
  readonly #schema: z.ZodType<Draft<EditorOperation>>;
  readonly #observed = new Map<string, DraftCopy<DraftOperation<Format>>>();
  readonly #listeners = new Set<() => void>();
  #version = 0;

  version = () => this.#version;

  constructor(installation: string, format: Format) {
    this.#prefix = `flame.deliverables.draft.${format}.${installation}.`;
    this.#format = format;
    const operation = editorEditSchemas[format].shape.operations.element;
    const revision = z.string().regex(/^[a-f0-9]{64}$/u);
    this.#schema = z.strictObject({
      base: revision,
      operations: z.array(operation),
      undo: z.array(z.array(operation)),
      origins: z
        .array(
          adoptedEditSchema.extend({ step: z.number().int().nonnegative() }),
        )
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
  }

  subscribe = (listener: () => void): (() => void) => {
    if (!this.#listeners.size)
      window.addEventListener("storage", this.#changed);
    this.#listeners.add(listener);
    return () => {
      this.#listeners.delete(listener);
      if (!this.#listeners.size)
        window.removeEventListener("storage", this.#changed);
    };
  };

  #changed = (event: StorageEvent): void => {
    if (event.key === null || event.key.startsWith(this.#prefix))
      this.#publish();
  };

  #publish(): void {
    this.#version++;
    for (const listener of this.#listeners) listener();
  }

  #read(id: string) {
    try {
      return localStorage.getItem(this.#prefix + id);
    } catch (error) {
      if (!unavailable(error)) throw error;
      return undefined;
    }
  }

  get(id: string): DraftObservation<DraftOperation<Format>> {
    const previous = this.#observed.get(id);
    const stored = this.#read(id);
    if (previous?.pending !== undefined && previous.pending !== stored) {
      if (stored === undefined || stored === (previous.stored ?? null))
        return { ...previous, problem: previous.draft ? "write" : "clear" };
      if (previous.draft) return { ...previous, problem: "changed" };
    }
    if (stored === undefined)
      return {
        stored: previous?.stored,
        draft: previous?.draft,
        problem: "read",
      };
    if (previous?.stored === stored && previous.pending === undefined)
      return previous;
    const draft =
      previous?.pending === stored
        ? previous.draft
        : stored === null
          ? undefined
          : this.#decode(stored);
    const observed = { stored, draft };
    this.#observed.set(id, observed);
    return observed;
  }

  #decode(encoded: string): Draft<DraftOperation<Format>> | undefined {
    let value: unknown;
    try {
      value = JSON.parse(encoded);
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
      return undefined;
    }
    const parsed = this.#schema.safeParse(value);
    if (!parsed.success) return undefined;
    const { base, operations, undo, origins, review } = parsed.data;
    const allowed: readonly string[] = STAGED_OPERATIONS[this.#format];
    const staged = (
      edits: EditorOperation[],
    ): edits is DraftOperation<Format>[] =>
      edits.every((edit) => allowed.includes(edit.type));
    return staged(operations) && undo.every(staged)
      ? draftOrAbsent({ base, operations, undo, origins, review })
      : undefined;
  }

  update(id: string, mutate: DraftUpdate<DraftOperation<Format>>): void {
    // A command updates the latest value for this document. A render snapshot
    // can outlive a different window's edit or a delayed save acknowledgement.
    const current = this.get(id);
    const draft = draftOrAbsent(mutate(current.draft));
    if (draft === current.draft) return;
    this.#persist(id, current.stored, draft);
    this.#publish();
  }

  retry(id: string) {
    const current = this.get(id);
    if (current.problem && current.problem !== "read")
      this.#persist(id, current.stored, current.draft);
    this.#publish();
  }

  #persist(
    id: string,
    previous: string | null | undefined,
    draft: Draft<DraftOperation<Format>> | undefined,
  ) {
    const key = this.#prefix + id;
    const encoded = draft ? JSON.stringify(draft) : null;
    const stored = this.#read(id);
    if (
      stored !== undefined &&
      (stored === (previous ?? null) || stored === encoded)
    ) {
      try {
        if (stored !== encoded) {
          if (encoded === null) localStorage.removeItem(key);
          else localStorage.setItem(key, encoded);
        }
        this.#observed.set(id, { stored: encoded, draft });
        return;
      } catch (error) {
        if (!unavailable(error)) throw error;
      }
    }
    this.#observed.set(id, { stored: previous, draft, pending: encoded });
  }
}
