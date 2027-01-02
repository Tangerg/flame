import { handoffFocus } from "@flame/ui";

/** Puts the caret where the work in a view begins, whenever the reader opens that view. */
export function createOpenedView() {
  const fields = new Map<string, HTMLElement>();
  let opened: { id: string; input: AbortController } | undefined;

  function forget(): void {
    opened?.input.abort();
    opened = undefined;
  }

  function enter(): void {
    const field = opened && fields.get(opened.id);
    if (field && handoffFocus(field.ownerDocument.documentElement, field)) forget();
  }

  return {
    forget,
    /** The reader opens the view. Lasts until they do something else. */
    remember(id: string): void {
      forget();
      const input = new AbortController();
      const options = { capture: true, signal: input.signal };
      window.addEventListener("pointerdown", forget, options);
      window.addEventListener("keydown", forget, options);
      // A dialog that opened the view keeps the focus until it is gone.
      window.addEventListener("focusin", enter, options);
      opened = { id, input };
      enter();
    },
    focusWhenOpened(id: string, field: HTMLElement): () => void {
      fields.set(id, field);
      enter();
      return () => {
        if (fields.get(id) === field) fields.delete(id);
      };
    },
  };
}
