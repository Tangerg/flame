import { useState, type HTMLAttributes } from "react";
import { isImeKey } from "./keyboard";

type PressEvents<Element extends HTMLElement> = Pick<
  HTMLAttributes<Element>,
  "onKeyDown" | "onKeyUp" | "onBlur"
>;

export function useKeyboardPress<Element extends HTMLElement>({
  onKeyDown,
  onKeyUp,
  onBlur,
}: PressEvents<Element>) {
  const [heldKey, setHeldKey] = useState<"Enter" | " " | null>(null);

  // Native :active does not cover a held Enter key. Base UI still owns activation.
  const events: PressEvents<Element> = {
    onKeyDown(event) {
      onKeyDown?.(event);
      if (
        !event.defaultPrevented &&
        !event.repeat &&
        !isImeKey(event.nativeEvent) &&
        event.target === event.currentTarget &&
        (event.key === "Enter" || event.key === " ")
      ) {
        setHeldKey(event.key);
      }
    },
    onKeyUp(event) {
      setHeldKey((held) => (event.key === held ? null : held));
      onKeyUp?.(event);
    },
    onBlur(event) {
      setHeldKey(null);
      onBlur?.(event);
    },
  };
  return { pressed: heldKey !== null, events };
}
