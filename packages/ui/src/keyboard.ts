export function isImeKey(event: {
  isComposing?: boolean;
  keyCode: number;
}): boolean {
  return event.isComposing === true || event.keyCode === 229;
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
