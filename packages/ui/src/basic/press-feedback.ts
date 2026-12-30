import { useState, type HTMLAttributes, type PointerEvent } from "react";
import { isImeKey } from "../keyboard";

type PressEvents<Element extends HTMLElement> = Pick<
  HTMLAttributes<Element>,
  | "onKeyDown"
  | "onKeyUp"
  | "onBlur"
  | "onPointerDown"
  | "onPointerUp"
  | "onPointerCancel"
  | "onLostPointerCapture"
>;

export function usePressFeedback<Element extends HTMLElement>(
  {
    onKeyDown,
    onKeyUp,
    onBlur,
    onPointerDown,
    onPointerUp,
    onPointerCancel,
    onLostPointerCapture,
  }: PressEvents<Element>,
  { allowSpace = true }: { allowSpace?: boolean } = {},
) {
  const [heldKey, setHeldKey] = useState<"Enter" | " " | null>(null);
  const [touchPointer, setTouchPointer] = useState<number | null>(null);
  const releaseTouch = (event: PointerEvent<Element>) =>
    setTouchPointer((held) => (event.pointerId === held ? null : held));

  // Native :active can miss a held Enter key or a touch press. Base UI still owns activation.
  const events: PressEvents<Element> = {
    onKeyDown(event) {
      onKeyDown?.(event);
      if (
        !event.defaultPrevented &&
        !event.repeat &&
        !isImeKey(event.nativeEvent) &&
        event.target === event.currentTarget &&
        (event.key === "Enter" || (allowSpace && event.key === " "))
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
    onPointerDown(event) {
      onPointerDown?.(event);
      if (
        event.pointerType === "touch" &&
        event.isPrimary &&
        !event.defaultPrevented
      ) {
        setTouchPointer(event.pointerId);
      }
    },
    onPointerUp(event) {
      releaseTouch(event);
      onPointerUp?.(event);
    },
    onPointerCancel(event) {
      releaseTouch(event);
      onPointerCancel?.(event);
    },
    onLostPointerCapture(event) {
      releaseTouch(event);
      onLostPointerCapture?.(event);
    },
  };
  return { pressed: heldKey !== null || touchPointer !== null, events };
}
