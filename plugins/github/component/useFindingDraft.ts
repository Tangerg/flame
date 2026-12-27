import { useCallback, useEffect } from "react";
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
  const [kept, setKept] = useKeptState(
    context,
    `finding/${scope}`,
    parseDrafts,
  );
  const draft = revision ? kept?.[revision] : undefined;
  const keep = useCallback(
    (next: typeof draft) => {
      if (!revision) return;
      setKept((all) => {
        if ((!next || next.pending) && all?.[revision] !== draft) return all;
        if (next) return { ...all, [revision]: next };
        return all && without(all, revision);
      });
    },
    [revision, draft, setKept],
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
  return { draft, keep };
}
