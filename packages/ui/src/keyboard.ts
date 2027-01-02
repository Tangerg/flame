import { useEffect, type KeyboardEvent as ReactKeyboardEvent } from "react";

export function isImeKey(event: {
  isComposing?: boolean;
  keyCode: number;
}): boolean {
  return event.isComposing === true || event.keyCode === 229;
}

/**
 * Where the arrow keys, Home and End lead in a column of rows, seen from row
 * `at`. From outside the rows, which is -1, up leads to the last one. Given how
 * many rows make a `page`, the page keys lead somewhere too.
 */
export function rowByKey(
  event: ReactKeyboardEvent,
  at: number,
  rows: number,
  page?: number,
): number | undefined {
  if (
    event.defaultPrevented ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    isImeKey(event.nativeEvent)
  ) {
    return;
  }
  const row = {
    ArrowUp: at < 0 ? rows - 1 : at - 1,
    ArrowDown: at + 1,
    Home: 0,
    End: rows - 1,
    ...(page && { PageUp: at - page, PageDown: at + page }),
  }[event.key];
  return row === undefined ? row : Math.max(0, Math.min(row, rows - 1));
}

/** Takes the focus where `rowByKey` leads from the row that has it. */
export function focusRowByKey(
  event: ReactKeyboardEvent,
  rows: readonly HTMLElement[],
): void {
  const at = rows.findIndex((row) => row === event.target);
  const next = at < 0 ? undefined : rowByKey(event, at, rows.length);
  if (next === undefined) return;
  event.preventDefault();
  event.stopPropagation();
  rows[next]!.focus();
}

/**
 * Takes an Escape that was pressed in this element and that nobody has used,
 * and tells whether to act on it: a held key counts once. One that ends an
 * input method belongs to the field, and one from a popup was pressed in here
 * for React only.
 */
export function takeEscape(event: ReactKeyboardEvent): boolean {
  if (
    event.key !== "Escape" ||
    event.defaultPrevented ||
    isImeKey(event.nativeEvent) ||
    !event.currentTarget.contains(event.target as Node)
  ) {
    return false;
  }
  event.preventDefault();
  event.stopPropagation();
  return !event.repeat;
}

export function isUndoKey(event: KeyboardEvent): boolean {
  return (
    event.metaKey !== event.ctrlKey &&
    !event.shiftKey &&
    !event.altKey &&
    event.key.toLowerCase() === "z"
  );
}

const FOCUS_KEYS = new Set([
  "Tab",
  "ArrowUp",
  "ArrowDown",
  "ArrowLeft",
  "ArrowRight",
  "Home",
  "End",
  "PageUp",
  "PageDown",
]);

let lastKey = "";
const noteKey = ({ key }: KeyboardEvent) => {
  lastKey = key;
};
const forgetKey = () => {
  lastKey = "";
};
// Every caller adds the same two listeners, of which the window keeps one each.
function followKeys() {
  window.addEventListener("keydown", noteKey, true);
  window.addEventListener("pointerdown", forgetKey, true);
}
const focusFollowsKeys = () => FOCUS_KEYS.has(lastKey);

/** Tells whether the focus goes where someone takes it, not to where a closed popup gives it back. */
export function useFocusFollowsKeys(): () => boolean {
  useEffect(followKeys, []);
  return focusFollowsKeys;
}

const onMac = () => /mac/i.test(navigator.platform);

export function findKeyLabel(): string {
  return onMac() ? "⌘F" : "Ctrl+F";
}

export function isFindKey(event: {
  isComposing?: boolean;
  keyCode: number;
  key: string;
  metaKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
}): boolean {
  return (
    !isImeKey(event) &&
    event.metaKey === onMac() &&
    event.ctrlKey !== onMac() &&
    !event.altKey &&
    !event.shiftKey &&
    event.key.toLowerCase() === "f"
  );
}
