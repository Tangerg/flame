import { useState } from "react";
import { addressText, type Address, type Opened, type Part } from "./address";
import type { Quote } from "./passages";

interface Step {
  opened?: Opened;
  /** The conclusion that is being written. */
  writing?: boolean;
  /** The passage of that conclusion which another one is looked for. */
  replacing?: Quote;
}

interface Visit {
  /** The address it belongs to, which a link may replace. */
  at: string;
  /** The list it began in. */
  part: Part;
  /** The row of that list. */
  row?: HTMLElement;
  now: Step;
  before: readonly Step[];
}

/** Where the reader is in the view, and the way back from there. */
export function usePlaces(
  address: Address,
  onAddress: (address: Address) => void,
  isDrafting: boolean,
) {
  const { projectId, opened } = address;
  const [visit, setVisit] = useState<Visit>();
  const own = visit?.at === addressText(address) ? visit : undefined;
  const { part, row, now }: Pick<Visit, "part" | "row" | "now"> = own ?? {
    part: opened?.part ?? visit?.part ?? "materials",
    now: { opened },
  };
  // Nothing is opened from an empty form, so without a draft the one on the
  // way back is done with.
  const before = (own?.before ?? []).filter(
    ({ writing }) => isDrafting || !writing,
  );

  function go(next: Omit<Visit, "at">) {
    const address = { projectId, opened: next.now.opened };
    setVisit({ ...next, at: addressText(address) });
    onAddress(address);
  }
  const enter = (step: Step, from?: HTMLElement) =>
    now.opened || now.writing
      ? go({ part, row, now: step, before: [...before, now] })
      : go({ part, row: from, now: step, before: [] });

  return {
    /** The list that is shown, or that stands behind what is opened. */
    part,
    row,
    opened: now.opened,
    isWriting: now.writing ?? false,
    replacing: now.replacing,
    show: (part: Part) => go({ part, now: {}, before: [] }),
    /** Opens a record, from its row in the list or from within another one. */
    open: (opened: Opened, row?: HTMLElement) => enter({ opened }, row),
    /** Looks in a material for what a conclusion cites instead of a passage. */
    replace: (replacing: Quote, opened: Opened) => enter({ opened, replacing }),
    /** Opens the form, or goes back to it. One conclusion is written at a time. */
    write(from?: HTMLElement) {
      const form = before.findIndex(({ writing }) => writing);
      if (form === -1) {
        enter({ writing: true }, from);
      } else {
        go({
          part,
          row,
          now: { writing: true },
          before: before.slice(0, form),
        });
      }
    },
    /** Goes to another place in the opened record. */
    turn: (opened: Opened) =>
      go({ part, row, now: { ...now, opened }, before }),
    /** Puts a record in the place of the form that has written it. */
    settle: (opened: Opened) =>
      go({
        part,
        row,
        now: { opened },
        before: before.filter(
          ({ opened: earlier }) =>
            earlier?.part !== opened.part || earlier.id !== opened.id,
        ),
      }),
    back: () =>
      go({
        part,
        row,
        now: before.at(-1) ?? {},
        before: before.slice(0, -1),
      }),
  };
}

export type Places = ReturnType<typeof usePlaces>;
