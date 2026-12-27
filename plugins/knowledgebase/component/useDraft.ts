import { useEffect, useEffectEvent } from "react";
import { useKeptState, type WorkbenchContext } from "@flame/component-sdk";
import { parseDraft, withFound } from "./draft";
import type { Material, Operations } from "./operations";
import { findAgain } from "./passages";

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
  return [draft, setDraft, issue] as const;
}
