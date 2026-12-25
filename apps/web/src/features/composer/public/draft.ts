import { useComposer } from "@/features/composer/public/composer";

export { parseComposerSlashCommand } from "@/features/composer/domain/draft";

export function useComposerText(): string {
  const composerAccess = useComposer();

  return composerAccess.useText();
}
