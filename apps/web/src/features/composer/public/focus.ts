import type { ComposerAccess } from "./composer";
import type { ComposerFocusPresentation } from "@/features/composer/application/state";

export function focusComposer(composerAccess: ComposerAccess): void {
  composerAccess.focus();
}

export function captureComposerFocus(composerAccess: ComposerAccess): () => void {
  return composerAccess.captureFocus();
}

export function registerComposerFocusPresentation(
  composerAccess: ComposerAccess,
  present: ComposerFocusPresentation,
): () => void {
  return composerAccess.registerFocusPresentation(present);
}
