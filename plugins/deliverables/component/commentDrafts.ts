import { useCallback } from "react";
import { useKeptState, type WorkbenchContext } from "@flame/component-sdk";
import { z } from "zod/v4";
import { FIELD_LIMITS } from "../contracts/limits";

const id = z.string().regex(/^[a-f0-9]{64}$/u);
const drafts = z.record(
  z.string(),
  z.strictObject({
    text: z.string().min(1),
    revision: id,
    object: z.string().min(1).max(2048).optional(),
    quote: z.string().max(FIELD_LIMITS.quote).optional(),
    pending: z.string().optional(),
  }),
);

type Drafts = z.infer<typeof drafts>;

function without(all: Drafts, key: string) {
  const { [key]: _, ...rest } = all;
  return Object.keys(rest).length ? rest : undefined;
}

export function useCommentDrafts(context: WorkbenchContext) {
  const [kept, keep] = useKeptState(
    context,
    "comments",
    (value) => drafts.safeParse(value).data,
  );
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
        edit(next: Drafts[string]) {
          keep((all) =>
            next.text ? { ...all, [key]: next } : all && without(all, key),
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
