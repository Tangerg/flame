import { useRef, type RefObject } from "react";
import { handoffFocus, ownsFocus } from "../focus";

/** Whether the focus is for a popup to hand back to what opened it. */
export function ownsPopupFocus(
  trigger: HTMLElement | null | undefined,
  popup: HTMLElement | null,
): trigger is HTMLElement {
  return (
    !!trigger?.isConnected &&
    (ownsFocus(trigger) || (!!popup && ownsFocus(popup)))
  );
}

export interface ChoiceOrigin {
  field: RefObject<HTMLElement | null>;
  /** Puts the caret back where that takes more than the focus. */
  capture?(field: HTMLElement): (() => boolean) | null;
}

function captureFocus(field: HTMLElement) {
  return () => handoffFocus(field.ownerDocument.documentElement, field);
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
      const restore = field && (origin.capture ?? captureFocus)(field);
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
