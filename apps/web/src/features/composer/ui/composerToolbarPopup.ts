import { useCallback, useRef } from "react";
import { useComposer } from "@/features/composer/public/composer";

const COMPOSER_SURFACE = '[data-slot="composer-root"]';

export function useComposerToolbarAnchor() {
  const triggerRef = useRef<HTMLButtonElement>(null);

  const anchor = useCallback(() => {
    const trigger = triggerRef.current;
    const surface = trigger?.closest(COMPOSER_SURFACE);
    if (!trigger || !surface) return trigger;
    // Track the surface's size while keeping the popup aligned to its own trigger.
    return {
      contextElement: surface,
      getBoundingClientRect: () => {
        const button = trigger.getBoundingClientRect();
        const frame = surface.getBoundingClientRect();
        return new DOMRect(button.left, frame.top, button.width, frame.height);
      },
    };
  }, []);

  return { anchor, triggerRef };
}

export function useComposerChoicePopup() {
  const composer = useComposer();
  const { anchor, triggerRef } = useComposerToolbarAnchor();
  const popupRef = useRef<HTMLDivElement>(null);
  const restoreDraftFocus = useRef<(() => boolean) | null>(null);
  const choseValue = useRef(false);

  return {
    anchor,
    triggerRef,
    popupRef,
    onOpenChange(open: boolean) {
      if (!open) return;
      const input = triggerRef.current
        ?.closest(COMPOSER_SURFACE)
        ?.querySelector<HTMLElement>('[data-slot="composer-input"]');
      restoreDraftFocus.current = input ? composer.captureEditorFocusReturn(input) : null;
      choseValue.current = false;
    },
    resumeDraftAfterChoice() {
      choseValue.current = true;
    },
    captureDraftResume() {
      const restore = restoreDraftFocus.current;
      const trigger = triggerRef.current;
      return () => {
        if (
          !restore ||
          !trigger ||
          restore !== restoreDraftFocus.current ||
          trigger !== triggerRef.current
        )
          return;
        choseValue.current = true;
        // An acknowledged choice can finish after the menu has already returned focus.
        if (trigger.ownerDocument.activeElement === trigger) restore();
      };
    },
    finalFocus() {
      const trigger = triggerRef.current;
      if (!trigger) return false;
      const { activeElement, body } = trigger.ownerDocument;
      if (
        activeElement !== trigger &&
        activeElement !== body &&
        !popupRef.current?.contains(activeElement)
      )
        return false;
      if (!choseValue.current || !restoreDraftFocus.current) return true;
      restoreDraftFocus.current();
      return false;
    },
  };
}
