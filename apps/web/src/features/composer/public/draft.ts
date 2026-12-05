import { useComposer, type ComposerAccess } from "@/features/composer/public/composer";

export { parseComposerSlashCommand } from "@/features/composer/domain/draft";
export type { RequestDraftReplacementConfirmation } from "@/features/composer/application/state";

export function useComposerText(): string {
  const composerAccess = useComposer();

  return composerAccess.useText();
}

export function startComposerFileReference(composerAccess: ComposerAccess, prefix?: string): string {
  return composerAccess.startFileReference(prefix);
}

export function startComposerSlashCommand(
  composerAccess: ComposerAccess,
  command?: string,
): string {
  return composerAccess.startSlashCommand(command);
}
