import { use, useRef } from "react";
import { useComposer } from "@/features/composer/public/composer";
import { ComposerCapabilities } from "./composerCapabilities";

export function useComposerChoicePopup() {
  const composer = useComposer();
  const { surface } = use(ComposerCapabilities);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popupRef = useRef<HTMLDivElement>(null);
  const restoreDraftFocus = useRef<(() => boolean) | null>(null);
  const choseValue = useRef(false);

  function finalFocus() {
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
  }

  return {
    anchor: surface,
    triggerRef,
    popupRef,
    onOpenChange(open: boolean) {
      if (!open) return;
      const input = surface?.current?.querySelector<HTMLElement>('[data-slot="composer-input"]');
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
        // The acknowledged change can remove the trigger before the exit animation finishes.
        if (popupRef.current || trigger.ownerDocument.activeElement === trigger) finalFocus();
      };
    },
    finalFocus,
  };
}
