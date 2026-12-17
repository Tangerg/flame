import { use, useRef } from "react";
import { useComposer } from "@/features/composer/public/composer";
import { ComposerCapabilities } from "./composerCapabilities";

export function useComposerChoicePopup() {
  const composer = useComposer();
  const { surface, input } = use(ComposerCapabilities);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popupRef = useRef<HTMLDivElement>(null);
  const restoreDraftFocus = useRef<(() => boolean) | null>(null);
  const pressedFromDraft = useRef(false);
  const returnToDraft = useRef(false);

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
    if (!returnToDraft.current || !restoreDraftFocus.current) return true;
    restoreDraftFocus.current();
    return false;
  }

  return {
    anchor: surface,
    trigger: {
      ref: triggerRef,
      // A pointer press can move focus to the trigger before the popup opens.
      onPointerDownCapture() {
        pressedFromDraft.current = input?.current?.matches(":focus") ?? false;
      },
      onKeyDownCapture() {
        pressedFromDraft.current = false;
      },
    },
    popupRef,
    onOpenChange(open: boolean) {
      if (!open) return;
      restoreDraftFocus.current = input?.current
        ? composer.captureEditorFocusReturn(input.current)
        : null;
      returnToDraft.current = pressedFromDraft.current;
      pressedFromDraft.current = false;
    },
    resumeDraftAfterChoice() {
      returnToDraft.current = true;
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
        returnToDraft.current = true;
        // The acknowledged change can remove the trigger before the exit animation finishes.
        if (popupRef.current || trigger.ownerDocument.activeElement === trigger) finalFocus();
      };
    },
    finalFocus,
  };
}
