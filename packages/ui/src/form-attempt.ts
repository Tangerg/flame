import type { KeyboardEvent } from "react";
import { isImeKey } from "./keyboard";

export const FIELD_CONTROL =
  ':is(input,textarea,button,[tabindex]):not(:disabled,[tabindex="-1"])';
const REFUSED_FIELD = '[data-slot="form-field"][data-invalid]';

/** In a refused group, the control that the refusal is about. */
export function refusedControl(form: HTMLElement | null) {
  const field = form?.querySelector(REFUSED_FIELD);
  return (
    field?.querySelector<HTMLElement>('[aria-invalid="true"]') ??
    field?.querySelector<HTMLElement>(FIELD_CONTROL)
  );
}

/** Lets Cmd or Ctrl with Enter submit from a field that takes new lines too. */
export function submitFromAnywhere(event: KeyboardEvent<HTMLFormElement>) {
  if (
    event.key !== "Enter" ||
    !(event.metaKey || event.ctrlKey) ||
    event.defaultPrevented ||
    isImeKey(event.nativeEvent) ||
    // React also delivers the keys pressed in a popup of the form.
    !event.currentTarget.contains(event.target as Node)
  )
    return;
  event.preventDefault();
  // Enter presses this button by itself, so a disabled command stays out of reach.
  event.currentTarget
    .querySelector<HTMLButtonElement>('button[type="submit"]')
    ?.click();
}
