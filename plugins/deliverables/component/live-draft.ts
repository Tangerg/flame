import type { RevisionSide } from "@flame/ui";
import type { AdoptedEdit } from "../contracts/content";
import { canonicalJSON } from "@frame/sdk/json";

/**
 * A draft owns only unsubmitted intent; the native revision named by base
 * remains the authority that every expect value was read from.
 */
export interface Draft<Operation> {
  base: string;
  operations: Operation[];
  undo: Operation[][];
  origins?: (AdoptedEdit & { step: number })[];
  review?: { head: string; choices: Record<string, RevisionSide> };
}

export type DraftUpdate<Operation> = (
  current: Draft<Operation> | undefined,
) => Draft<Operation> | undefined;

export type EditTarget =
  | { kind: "object"; owner: string }
  | { kind: "field"; owner: string; type: string; id: string };

export function fieldTarget(
  edit: { type: string; id: string },
  owner = edit.id,
): EditTarget {
  return { kind: "field", owner, type: edit.type, id: edit.id };
}

export function mergeDraftEdits<Operation>(
  draft: Draft<Operation>,
  incoming: Operation[],
  targetOf: (operation: Operation) => EditTarget | undefined,
): Draft<Operation> {
  const targets = incoming
    .map(targetOf)
    .filter((target) => target !== undefined);
  const operations = [
    ...draft.operations.filter((operation) => {
      const prior = targetOf(operation);
      return (
        !prior ||
        !targets.some(
          (next) =>
            next.owner === prior.owner &&
            (next.kind === "object" ||
              prior.kind === "object" ||
              (next.type === prior.type && next.id === prior.id)),
        )
      );
    }),
    ...incoming,
  ];
  return same(operations, draft.operations) ? draft : edited(draft, operations);
}

export type Reconciliation<Operation> = { operation: Operation } & (
  | { status: "applied" }
  | { status: "missing" }
  | { status: "clean"; rebased: Operation }
  | { status: "conflict"; rebased: Operation }
);

export const same = (left: unknown, right: unknown) =>
  canonicalJSON(left) === canonicalJSON(right);

export function edited<Operation>(
  draft: Draft<Operation>,
  operations: Operation[],
): Draft<Operation> {
  const step = draft.undo.length;
  // Only an untouched operation carries attribution into the next undo step.
  // Equal text typed later or an edit re-addressed during rebase is a new edit.
  const carried = draft.origins?.flatMap((origin) => {
    if (origin.step !== step) return [];
    const position = operations.indexOf(draft.operations[origin.position]!);
    return position < 0 ? [] : [{ ...origin, step: step + 1, position }];
  });
  return {
    base: draft.base,
    operations,
    undo: [...draft.undo, draft.operations],
    origins: carried?.length ? [...draft.origins!, ...carried] : draft.origins,
  };
}

export function undone<Operation>(draft: Draft<Operation>): Draft<Operation> {
  if (!draft.undo.length) return draft;
  return {
    base: draft.base,
    operations: draft.undo.at(-1)!,
    undo: draft.undo.slice(0, -1),
    origins: draft.origins?.filter((origin) => origin.step < draft.undo.length),
  };
}

export function reviewDraft<Operation>(
  draft: Draft<Operation>,
  head: string,
  results: Reconciliation<Operation>[],
) {
  const choices = draft.review?.head === head ? draft.review.choices : {};
  const operations: Operation[] = [];
  let remaining = 0;
  results.forEach((result, index) => {
    if (result.status === "applied") return;
    if (result.status === "clean") {
      operations.push(result.rebased);
      return;
    }
    if (choices[index] === "theirs") return;
    if (result.status === "conflict" && choices[index] === "mine") {
      operations.push(result.rebased);
    } else {
      remaining++;
    }
  });
  const next: Draft<Operation> | undefined = remaining
    ? undefined
    : { base: head, operations, undo: [] };
  return { remaining, next, choices };
}

export function operationsJSON(operations: readonly unknown[]): string {
  return canonicalJSON({ operations });
}
