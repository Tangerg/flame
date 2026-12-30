import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  type MouseEvent,
} from "react";

/**
 * Hidden, inert and aria-hidden subtrees are not presented to every user, so
 * focus must never land in one.
 */
export function isConcealed(element: Element): boolean {
  return element.closest("[hidden], [inert], [aria-hidden='true']") !== null;
}

export function availableFocusTarget(
  target: HTMLElement | null | undefined,
): target is HTMLElement {
  if (
    !target?.isConnected ||
    isConcealed(target) ||
    target.matches(":disabled")
  ) {
    return false;
  }
  return target.checkVisibility({ visibilityProperty: true });
}

export function handoffFocus(
  source: HTMLElement,
  target: HTMLElement | null | undefined,
): boolean {
  if (
    !source.contains(source.ownerDocument.activeElement) ||
    target?.ownerDocument !== source.ownerDocument ||
    !availableFocusTarget(target)
  ) {
    return false;
  }
  target.focus({ preventScroll: true });
  return target.ownerDocument.activeElement === target;
}

/** Whether the focus is in the panel of a place, around it or nowhere, not with a reader at work elsewhere. */
export function isReaderAt(place: HTMLElement): boolean {
  const { activeElement } = place.ownerDocument;
  return (
    !activeElement ||
    activeElement.contains(place) ||
    Boolean(place.closest('[data-slot="panel"]')?.contains(activeElement))
  );
}

/**
 * Moves the focus to what a link leads to. That can take a while to appear, and
 * comes back with its session, so a reader at work elsewhere keeps the focus.
 */
export function bringFocus(place: HTMLElement | null) {
  if (place && isReaderAt(place)) place.focus({ preventScroll: true });
}

export function useFocusExit(onExit: (from: HTMLElement) => void) {
  const current = useRef(onExit);
  useLayoutEffect(() => {
    current.current = onExit;
  }, [onExit]);
  return useCallback((from: HTMLElement | null) => {
    if (!from) return;
    return () => {
      if (from.contains(from.ownerDocument.activeElement)) {
        current.current(from);
      }
    };
  }, []);
}

export function useDialogButtonFocus(blocked: boolean) {
  const cancel = useRef<HTMLButtonElement>(null);
  const confirm = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (blocked && confirm.current) {
      handoffFocus(confirm.current, cancel.current);
    }
  }, [blocked]);
  return { cancel, confirm };
}

/** As with Tab, a press selects the whole value for the next one to replace. */
export function selectOnPress(event: MouseEvent<HTMLInputElement>): void {
  const input = event.currentTarget;
  if (input === input.ownerDocument.activeElement) return;
  event.preventDefault();
  input.focus();
  input.select();
}

/** The ref of an auto-focused field that holds text: typing continues that text. */
export function caretToEnd(
  field: HTMLInputElement | HTMLTextAreaElement | null,
): void {
  field?.setSelectionRange(field.value.length, field.value.length);
}

const RECORD = '[data-slot="record-list"] > *';

export function recordRow(list: ParentNode, id: string) {
  return list.querySelector<HTMLButtonElement>(
    `[data-record-id="${CSS.escape(id)}"]`,
  );
}

/** The region an element is in, or the body of the panel whose controls it belongs to. */
function regionOf(element: HTMLElement) {
  const body = element
    .closest('[data-slot="panel"]')
    ?.querySelector<HTMLElement>('[data-slot="panel-body"][tabindex]');
  return body && !body.contains(element)
    ? body
    : element.parentElement?.closest<HTMLElement>("[tabindex]");
}

/** Who takes over from an element that goes: the next record, else the one before, else the region of both. */
function heirsOf(element: HTMLElement): HTMLElement[] {
  const record = element.closest<HTMLElement>(RECORD);
  const region = regionOf(record ?? element);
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
    const disclosure = place.matches("[data-record-disclosure]")
      ? place
      : place.querySelector(":scope > [data-record-disclosure]");
    const button = disclosure
      ? disclosure.querySelector<HTMLElement>(
          '[data-slot="disclosure-trigger"]',
        )
      : place.querySelector<HTMLElement>(
          ':scope > [data-slot="record-button"]',
        );
    if (availableFocusTarget(button)) return button;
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
