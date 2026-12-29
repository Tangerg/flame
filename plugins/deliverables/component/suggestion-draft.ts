import { canonicalJSON } from "@frame/sdk/json";
import { edited, type Draft } from "./live-draft";
import type { Suggestion } from "./types";

export type SuggestionMerge<Layout, Operation> = (
  draft: Draft<Operation>,
  layout: Layout,
  offered: Operation[],
) => Draft<Operation>;

export function suggestionDraft<T, Operation>(
  draft: Draft<Operation> | undefined,
  { id, revision }: Suggestion,
  layout: T,
  operations: Operation[],
  choices: number[],
  merge: SuggestionMerge<T, Operation>,
) {
  const base =
    draft?.base === revision
      ? draft
      : { base: revision, operations: [], undo: [] };
  const offered = choices.map((index) => operations[index]!);
  const next = base.operations.length
    ? merge(base, layout, offered)
    : edited(base, offered);
  const retained = new Set(next.operations);
  const replaces = base.operations.some((edit) => !retained.has(edit));
  const step = next.undo.length;
  const origins = [...(next.origins ?? [])];
  const used = new Set(
    origins.filter((link) => link.step === step).map((link) => link.position),
  );
  const positions = new Map<string, number[]>();
  next.operations.forEach((operation, position) => {
    if (used.has(position)) return;
    const key = canonicalJSON(operation);
    const matches = positions.get(key) ?? [];
    matches.push(position);
    positions.set(key, matches);
  });
  for (let i = choices.length - 1; i >= 0; i--) {
    const choice = choices[i]!;
    const position = positions.get(canonicalJSON(operations[choice]))?.pop();
    if (position !== undefined) {
      origins.push({ step, position, choice, suggestion: id });
    }
  }
  return { draft: { ...next, origins }, replaces };
}
