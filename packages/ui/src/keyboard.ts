export function isImeKey(event: {
  isComposing?: boolean;
  keyCode: number;
}): boolean {
  return event.isComposing === true || event.keyCode === 229;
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
if (typeof window !== "undefined") {
  window.addEventListener("keydown", ({ key }) => (lastKey = key), true);
  window.addEventListener("pointerdown", () => (lastKey = ""), true);
}

/** Whether the focus goes where someone takes it, not to where a closed popup gives it back. */
export function focusFollowsKeys(): boolean {
  return FOCUS_KEYS.has(lastKey);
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
