import { useCallback } from "react";
import { useKeptState, type WorkbenchContext } from "@flame/component-sdk";
import { z } from "zod/v4";
import { FIELD_LIMITS, LIMITS } from "../contracts/limits";

const id = z.string().regex(/^[a-f0-9]{64}$/u);
const comments = z.record(
  z.string(),
  z.strictObject({
    text: z.string().min(1),
    revision: id,
    object: z.string().min(1).max(2048).optional(),
    quote: z.string().max(FIELD_LIMITS.quote).optional(),
    pending: z.string().optional(),
  }),
);

const page = z.number().int().min(1).max(LIMITS.renderPages);
const reviews = z.record(
  z.string(),
  z.strictObject({
    page,
    pages: z.array(page).max(LIMITS.renderPages),
    verdict: z.enum(["accepted", "changes_requested"]),
    notes: z.string(),
    pending: z.string().optional(),
  }),
);

const selections = z.record(z.string(), z.array(z.string()));

export function useSuggestionChoices(context: WorkbenchContext) {
  const [selected, keep, issue] = useKeptState(
    context,
    "suggestion-choices",
    (value) => selections.safeParse(value).data,
  );
  return { selected, keep, issue };
}

export type ReviewDraft = z.infer<typeof reviews>[string];

export function reviewKey(id: string, revision: string, render: string) {
  return [id, revision, render].join("/");
}

export function useCommentDrafts(context: WorkbenchContext) {
  return useAnnotationDrafts(context, "comments", comments);
}

export function useReviewDrafts(context: WorkbenchContext) {
  return useAnnotationDrafts(context, "reviews", reviews);
}

function without<T>(all: Record<string, T>, key: string) {
  const { [key]: _, ...rest } = all;
  return Object.keys(rest).length ? rest : undefined;
}

function useAnnotationDrafts<T extends { pending?: string }>(
  context: WorkbenchContext,
  name: string,
  schema: z.ZodType<Record<string, T>>,
) {
  const [kept, keep, issue] = useKeptState(
    context,
    name,
    (value) => schema.safeParse(value).data,
  );
  const temporary = new Set<string>();
  const uncleared = new Set<string>();
  if (issue && issue.kind !== "read") {
    for (const [key, value] of Object.entries(kept ?? {})) {
      if (issue.original?.[key] !== value) temporary.add(key.split("/")[0]!);
    }
    for (const key of Object.keys(issue.original ?? {})) {
      if (!kept?.[key]) uncleared.add(key.split("/")[0]!);
    }
  }
  const confirm = useCallback(
    (pending: string) => {
      keep((all) => {
        if (!all) return;
        const entry = Object.entries(all).find(
          ([, draft]) => draft.pending === pending,
        );
        return entry ? without(all, entry[0]) : all;
      });
    },
    [keep],
  );
  return {
    confirm,
    issue,
    temporary,
    uncleared,
    hasDraft(id: string) {
      return (
        !!kept &&
        Object.keys(kept).some((key) => key === id || key.startsWith(id + "/"))
      );
    },
    get(key: string) {
      const draft = kept?.[key];
      return {
        draft,
        edit(next: T | undefined) {
          keep((all) =>
            next ? { ...all, [key]: next } : all && without(all, key),
          );
        },
        submitted(pending: string) {
          if (!draft) return;
          keep((all) =>
            all?.[key] === draft
              ? { ...all, [key]: { ...draft, pending } }
              : all,
          );
        },
      };
    },
  };
}
