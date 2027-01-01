import { useMemo, useRef } from "react";
import { availableFocusTarget } from "../focus";
import { closestPanel, focusablePanelBody } from "./panel";

/** Whether the focus is nowhere, around a place or in the panel of it. */
export function isReaderAt(place: HTMLElement): boolean {
  const { activeElement } = place.ownerDocument;
  return (
    !activeElement ||
    activeElement.contains(place) ||
    Boolean(closestPanel(place)?.contains(activeElement))
  );
}

/**
 * Moves the focus to what a link leads to. That can take a while to appear, and
 * comes back with its page, so a reader at work elsewhere keeps the focus.
 */
export function bringFocus(place: HTMLElement | null) {
  if (place && isReaderAt(place)) place.focus({ preventScroll: true });
}

const LIST = "data-records";
const RECORD = `[${LIST}] > *`;
const CONTROL = "data-record-control";

/** Marks a list whose every child is a record. */
export const recordList = { [LIST]: "" };

/** Marks the button that stands for a record as a whole. */
export const recordControl = { [CONTROL]: "" };

/** Names a record, for `recordRow` to find it. */
export const namedRecord = (id: string | undefined) => ({
  "data-record-id": id,
});

export function recordRow(list: ParentNode, id: string) {
  return list.querySelector<HTMLButtonElement>(
    `[data-record-id="${CSS.escape(id)}"]`,
  );
}

/** The region around an element, or the body of the panel that it controls. */
export function focusRegion(element: HTMLElement) {
  const panel = closestPanel(element);
  const body = panel && focusablePanelBody(panel);
  return body && !body.contains(element)
    ? body
    : element.parentElement?.closest<HTMLElement>("[tabindex]");
}

/** Who takes over from an element: a record beside it, or else the region. */
function heirsOf(element: HTMLElement): HTMLElement[] {
  const record = element.closest<HTMLElement>(RECORD);
  const region = focusRegion(record ?? element);
  if (!record) return region ? [region] : [];
  const records = [
    ...(region ?? record.ownerDocument).querySelectorAll<HTMLElement>(RECORD),
  ].filter(
    (other) =>
      other === record || (!record.contains(other) && !other.contains(record)),
  );
  const at = records.indexOf(record);
  return [
    ...records.slice(at + 1),
    ...records.slice(0, at).reverse(),
    ...(region ? [region] : []),
  ];
}

/** Scrolls no further than it takes to show the record of a place, or the place itself. */
export function reveal(place: HTMLElement) {
  (place.closest(RECORD) ?? place).scrollIntoView({ block: "nearest" });
}

function firstPresented(places: readonly HTMLElement[]) {
  const place = places.find(
    (candidate) =>
      candidate.isConnected &&
      !candidate.matches(":disabled") &&
      candidate.checkVisibility({ visibilityProperty: true }),
  );
  if (place?.matches(RECORD)) {
    const control = place.querySelector<HTMLElement>(`[${CONTROL}]`);
    if (control?.closest(RECORD) === place && availableFocusTarget(control)) {
      return control;
    }
  }
  if (place && place.tabIndex < 0) place.tabIndex = -1;
  return place;
}

export function bequeathFocus(record: HTMLElement | null) {
  if (!record) return;
  return () => {
    const { ownerDocument: page } = record;
    const active = page.activeElement;
    if (!record.contains(active)) {
      const trigger = active
        ?.closest('[role="menu"]')
        ?.getAttribute("aria-labelledby");
      if (!trigger || !record.contains(page.getElementById(trigger))) return;
    }
    const heirs = heirsOf(record);
    // By then the owner has placed the focus itself, or the record is back.
    queueMicrotask(() => {
      if (!record.isConnected && page.activeElement === page.body) {
        firstPresented(heirs)?.focus({ preventScroll: true });
      }
    });
  };
}

/**
 * Where the focus goes once a dialog has closed: back to the control that opened
 * it. When that control left with its record, the next record takes the focus.
 * An opened record names its row as well, because its controls leave with it.
 */
export function useFocusReturn() {
  const places = useRef<HTMLElement[]>([]);
  return useMemo(
    () => ({
      openedFrom(opener: HTMLElement, row = opener) {
        places.current = [opener, row, ...heirsOf(row)];
      },
      finalFocus: () => firstPresented(places.current) ?? false,
    }),
    [],
  );
}
