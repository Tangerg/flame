import type { ComposerAccess } from "./composer";

export function recallPreviousComposerHistory(composerAccess: ComposerAccess): boolean {
  return composerAccess.recallPreviousHistory();
}

export function recallNextComposerHistory(composerAccess: ComposerAccess): boolean {
  return composerAccess.recallNextHistory();
}
