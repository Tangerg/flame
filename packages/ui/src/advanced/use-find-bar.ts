import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { availableFocusTarget } from "../focus";

export interface FindBarInput {
  readonly value: string;
  readonly selectionStart: number;
  readonly selectionEnd: number;
  readonly selectionDirection: "forward" | "backward" | "none";
  restoreFocus(): boolean;
}

interface FindOptions {
  captureFocusReturn?(origin: HTMLElement): (() => void) | null;
  returnFocus?(): void;
}

function rememberFocus(capture: FindOptions["captureFocusReturn"]) {
  const origin = document.activeElement;
  if (!(origin instanceof HTMLElement) || origin === document.body) {
    return () => false;
  }
  const restore = capture?.(origin);
  return () => {
    if (!availableFocusTarget(origin)) return false;
    if (restore) {
      restore();
    } else {
      origin.focus({ preventScroll: true });
    }
    return origin.ownerDocument.activeElement === origin;
  };
}

export function useFindBar({
  captureFocusReturn,
  returnFocus,
}: FindOptions = {}) {
  const ref = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const [opening, setOpening] = useState<{
    initial?: FindBarInput;
    restoreFocus(): boolean;
  } | null>(null);

  const show = useCallback(
    (initial?: FindBarInput) => {
      const input = inputRef.current;
      if (input && ref.current?.contains(input.ownerDocument.activeElement)) {
        input.focus();
        input.select();
        return;
      }
      setOpening({
        initial,
        restoreFocus:
          initial?.restoreFocus ?? rememberFocus(captureFocusReturn),
      });
    },
    [captureFocusReturn],
  );

  useLayoutEffect(() => {
    const input = inputRef.current;
    if (!input || !opening) return;
    const { initial } = opening;
    input.focus();
    if (initial) {
      input.setSelectionRange(
        initial.selectionStart,
        initial.selectionEnd,
        initial.selectionDirection,
      );
    } else {
      input.select();
    }
  }, [opening]);

  const dismiss = useCallback(() => setOpening(null), []);

  function close() {
    const bar = ref.current;
    dismiss();
    if (!opening || !bar) return;
    const page = bar.ownerDocument;
    const active = page.activeElement;
    if (active && active !== page.body && !bar.contains(active)) return;
    if (returnFocus) {
      returnFocus();
    } else if (!opening.restoreFocus()) {
      bar
        .closest<HTMLElement>('[role="region"]')
        ?.focus({ preventScroll: true });
    }
  }

  function captureInput(): FindBarInput | undefined {
    const input = inputRef.current;
    if (!opening || !input || input.ownerDocument.activeElement !== input) {
      return;
    }
    return {
      value: input.value,
      selectionStart: input.selectionStart ?? input.value.length,
      selectionEnd: input.selectionEnd ?? input.value.length,
      selectionDirection: input.selectionDirection ?? "none",
      restoreFocus: opening.restoreFocus,
    };
  }

  return {
    open: opening !== null,
    show,
    dismiss,
    close,
    captureInput,
    bar: { ref, inputRef, onClose: close },
  };
}
