import type { SplitSelection } from "@flame/ui";

/** Which of the terminals are in sight, and which one comes next. */
export interface Arrangement {
  /** The terminals of the last list, in its order. */
  readonly ids: readonly string[];
  readonly selection?: SplitSelection;
  /** Comes into sight as soon as the list has it. */
  readonly awaited?: SplitSelection;
  /** The reader opened a terminal that is not in the list yet. */
  readonly isOpening: boolean;
  /** Where the reader wants to type at once. */
  readonly asked?: string;
}

export const NOTHING_SHOWN: Arrangement = { ids: [], isOpening: false };

/** Keeps in sight what is open, and a neighbor in the place of what is gone. */
export function listed(
  state: Arrangement,
  ids: readonly string[],
): Arrangement {
  if (ids.join() === state.ids.join()) return state;
  return arrive({ ...state, ids, selection: settle(state, ids) });
}

function settle(
  { ids: former, selection }: Arrangement,
  ids: readonly string[],
): SplitSelection | undefined {
  const isOpen = (id: string) => ids.includes(id);
  const latest = ids.at(-1);
  if (!selection) return latest === undefined ? undefined : { active: latest };
  const { active, beside } = selection;
  if (isOpen(active)) {
    return beside === undefined || isOpen(beside) ? selection : { active };
  }
  if (beside !== undefined && isOpen(beside)) return { active: beside };
  const place = former.indexOf(active);
  const next =
    former.slice(place).find(isOpen) ??
    former.slice(0, place).findLast(isOpen) ??
    latest;
  return next === undefined ? undefined : { active: next };
}

function arrive(state: Arrangement): Arrangement {
  const { ids, awaited } = state;
  if (!awaited || !ids.includes(awaited.active)) return state;
  const { active, beside } = awaited;
  return {
    ids,
    selection:
      beside !== undefined && ids.includes(beside) ? awaited : { active },
    isOpening: false,
    asked: active,
  };
}

export function selected(
  state: Arrangement,
  selection: SplitSelection,
): Arrangement {
  const asked = state.asked === selection.active ? state.asked : undefined;
  return { ...state, selection, asked };
}

export function entered(state: Arrangement, asked: string): Arrangement {
  return { ...state, asked };
}

/** Brings a terminal into sight that the reader asked for in another view. */
export function sought(state: Arrangement, active: string): Arrangement {
  const { selection } = state;
  const beside =
    selection?.beside === active ? selection.active : selection?.beside;
  return arrive({ ...state, awaited: { active, beside } });
}

export function opening(state: Arrangement): Arrangement {
  return { ...state, isOpening: true };
}

export function opened(
  state: Arrangement,
  awaited: SplitSelection,
): Arrangement {
  return arrive({ ...state, awaited });
}

export function refused(state: Arrangement): Arrangement {
  return { ...state, isOpening: false };
}

/** The reader types in it now, or went on to something else. */
export function answered(state: Arrangement): Arrangement {
  return { ...state, asked: undefined };
}
