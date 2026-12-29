import { useEffect, useEffectEvent, useState } from "react";
import { useKeptState, type WorkbenchContext } from "@flame/component-sdk";
import {
  isBegun,
  newDraft,
  parseDraft,
  withFound,
  withQuote,
  type Draft,
} from "./draft";
import type { Material, Operations } from "./operations";
import { findAgain, type Quote } from "./passages";

/** The conclusion that is being written. It keeps up with the materials it cites. */
export function useDraft(
  context: WorkbenchContext,
  operations: Operations,
  project: string,
  materials: readonly Material[],
) {
  const [draft, setDraft, issue] = useKeptState(
    context,
    `conclusion.${project}`,
    parseDraft,
  );
  const [dropped, setDropped] = useState<Draft>();
  const cited = materials.filter(({ id }) =>
    draft?.quotes.some(({ documentId }) => documentId === id),
  );
  const follow = useEffectEvent(() => {
    for (const quote of draft?.quotes ?? []) {
      const newest = cited.find(({ id }) => id === quote.documentId);
      if (!newest || newest.revision === quote.revision) continue;
      void findAgain(operations, project, quote).then(
        (found) =>
          setDraft((current) =>
            current && current.id === draft?.id
              ? withFound(current, quote, found)
              : current,
          ),
        // It stays as it was cited, and is refused if it does not hold.
        () => undefined,
      );
    }
  });
  const versions = JSON.stringify([
    draft?.id,
    cited.map(({ id, revision }) => [id, revision]),
  ]);
  useEffect(() => follow(), [versions]);
  return {
    draft,
    issue,
    /** What was dropped last, while it can still be taken back. */
    dropped: draft ? undefined : dropped,
    change(change: Partial<Draft>) {
      setDraft((current = newDraft()) => {
        const next = { ...current, ...change };
        return isBegun(next) ? next : undefined;
      });
    },
    /** Cites a passage, in the place of another one if that is given. */
    cite(quote: Quote, instead?: Quote) {
      setDraft((current = newDraft()) => withQuote(current, quote, instead));
    },
    replace: (next: Draft) => setDraft(next),
    drop() {
      if (!draft) return;
      setDropped(draft);
      setDraft(undefined);
    },
    forgetDropped: () => setDropped(undefined),
    /** Takes in that a version was accepted. What was written since goes on from it. */
    accepted(submitted: Draft, revision: number) {
      if (submitted !== draft) return;
      setDraft((current) => {
        if (current === submitted) return undefined;
        return current?.id === submitted.id && current.base === submitted.base
          ? { ...current, base: revision }
          : current;
      });
    },
  };
}
