import type { KeyboardEvent } from "react";
import { availableFocusTarget } from "../focus";
import { isImeKey } from "../keyboard";

/** Marks a control with its label. */
export const FORM_FIELD = { "data-slot": "form-field" };

/** Marks controls under one label. They have no `Field` to refuse them. */
export function formFieldGroup(isRefused: boolean) {
  return { ...FORM_FIELD, "data-invalid": isRefused ? "" : undefined };
}

const FIELD_CONTROL =
  ':is(input,textarea,button,[tabindex]):not(:disabled,[tabindex="-1"])';
export const FORM_FIELD_CONTROL = `[data-slot="form-field"] ${FIELD_CONTROL}`;
const REFUSED_FIELD = '[data-slot="form-field"][data-invalid]';

export function firstEditableControl(
  root: Element | null | undefined,
  selector = FIELD_CONTROL,
) {
  if (!root) return;
  const controls = root.querySelectorAll<HTMLElement>(
    `${selector}:not([readonly], [aria-disabled="true"], [type="hidden"])`,
  );
  return Array.from(controls).find(availableFocusTarget);
}

/** In a refused group, the control that the refusal is about. */
export function refusedControl(form: HTMLElement | null) {
  const field = form?.querySelector(REFUSED_FIELD);
  return (
    field?.querySelector<HTMLElement>('[aria-invalid="true"]') ??
    field?.querySelector<HTMLElement>(FIELD_CONTROL)
  );
}

export function isSubmitKey(event: KeyboardEvent) {
  return (
    event.key === "Enter" &&
    (event.metaKey || event.ctrlKey) &&
    !event.defaultPrevented &&
    !isImeKey(event.nativeEvent)
  );
}

export function submitFromAnywhere(event: KeyboardEvent<HTMLFormElement>) {
  if (
    !isSubmitKey(event) ||
    // React also delivers the keys pressed in a popup of the form.
    !event.currentTarget.contains(event.target as Node)
  ) {
    return;
  }
  event.preventDefault();
  // Enter presses this button by itself, so a disabled command stays out of reach.
  event.currentTarget
    .querySelector<HTMLButtonElement>('button[type="submit"]')
    ?.click();
}
