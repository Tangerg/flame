import { useCallback, useEffect, useState } from "react";
import { useKeptState, type WorkbenchContext } from "@flame/component-sdk";
import { z } from "zod";
import { METHODS } from "./methods";
import type { Operations } from "./operations";

const drafts = z.record(
  z.string(),
  z.strictObject({
    subject: z.strictObject({
      path: z.string().min(1),
      previousPath: z.string().optional(),
      lines: z
        .strictObject({
          side: z.enum(["before", "after"]),
          start: z.int().positive(),
          end: z.int().positive(),
        })
        .refine(({ start, end }) => start <= end),
    }),
    text: z.string(),
    pending: z.string().optional(),
  }),
);

function parseDrafts(kept: unknown) {
  const stored = drafts.safeParse(kept).data;
  if (!stored) return;
  for (const [key, value] of Object.entries(stored)) {
    if (!value.text) delete stored[key];
  }
  return Object.keys(stored).length ? stored : undefined;
}

function without(all: z.infer<typeof drafts>, revision: string) {
  const { [revision]: _, ...rest } = all;
  return Object.keys(rest).length ? rest : undefined;
}

export function useFindingDraft(
  context: WorkbenchContext,
  operations: Operations,
  scope: string,
  revision: string | undefined,
  command: string | undefined,
) {
  const [kept, setKept, issue] = useKeptState(
    context,
    `finding/${scope}`,
    parseDrafts,
  );
  const [empty, setEmpty] = useState<{
    revision: string;
    draft: z.infer<typeof drafts>[string];
  }>();
  const saved = revision ? kept?.[revision] : undefined;
  const draft =
    saved ?? (empty?.revision === revision ? empty?.draft : undefined);
  const keep = useCallback(
    (next: typeof draft) => {
      if (!revision) return;
      setEmpty(next && !next.text ? { revision, draft: next } : undefined);
      if (!next?.text && !saved) return;
      setKept((all) => {
        if ((!next?.text || next.pending) && all?.[revision] !== saved) {
          return all;
        }
        if (next?.text) return { ...all, [revision]: next };
        return all && without(all, revision);
      });
    },
    [revision, saved, setKept],
  );
  useEffect(() => {
    if (!command) return;
    return operations.observeRecovery(METHODS.update, command, (result) => {
      if (result.type !== "confirmed") return;
      const id = result.output.selected?.id;
      if (!id) return;
      setKept((all) =>
        all?.[id]?.pending === command ? without(all, id) : all,
      );
    });
  }, [operations, command, setKept]);
  return { draft, keep, issue };
}
