import { useRef, type RefObject } from "react";

export function ownsPopupFocus(
  trigger: HTMLElement | null,
  popup: HTMLElement | null,
): trigger is HTMLElement {
  if (!trigger?.isConnected) return false;
  const { activeElement, body } = trigger.ownerDocument;
  return (
    activeElement === trigger ||
    activeElement === body ||
    !!popup?.contains(activeElement)
  );
}

export interface ChoiceOrigin {
  field: RefObject<HTMLElement | null>;
  capture(field: HTMLElement): (() => boolean) | null;
}

export function useChoiceFocus(origin?: ChoiceOrigin) {
  const trigger = useRef<HTMLButtonElement>(null);
  const popupRef = useRef<HTMLDivElement>(null);
  const fromField = useRef(false);
  const visit = useRef<{ restore: () => boolean; resume: boolean } | null>(
    null,
  );

  function finalFocus() {
    const opener = trigger.current;
    if (!ownsPopupFocus(opener, popupRef.current)) return false;
    const current = visit.current;
    if (!current?.resume) return true;
    // An early Escape can leave React restoring the trigger during the same commit.
    queueMicrotask(() => {
      if (
        visit.current === current &&
        trigger.current === opener &&
        ownsPopupFocus(opener, popupRef.current) &&
        !current.restore()
      ) {
        opener.focus({ preventScroll: true });
      }
    });
    return false;
  }

  return {
    trigger: {
      ref: trigger,
      onPointerDownCapture() {
        fromField.current = origin?.field.current?.matches(":focus") ?? false;
      },
      onKeyDownCapture() {
        fromField.current = false;
      },
    },
    popupRef,
    onOpenChange(open: boolean) {
      if (!open) return;
      const field = origin?.field.current;
      const restore = field && origin?.capture(field);
      visit.current = restore ? { restore, resume: fromField.current } : null;
      fromField.current = false;
    },
    resumeOnClose() {
      if (visit.current) visit.current.resume = true;
    },
    captureResume() {
      const current = visit.current;
      const opener = trigger.current;
      return () => {
        if (
          !current ||
          !opener ||
          visit.current !== current ||
          trigger.current !== opener
        ) {
          return;
        }
        current.resume = true;
        if (popupRef.current || opener.ownerDocument.activeElement === opener) {
          finalFocus();
        }
      };
    },
    finalFocus,
  };
}
