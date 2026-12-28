import { use } from "react";
import type { ChoiceOrigin } from "@flame/ui";
import { useComposer } from "@/features/composer/public/composer";
import { ComposerCapabilities } from "./composerCapabilities";

export function useComposerChoiceOrigin(): ChoiceOrigin | undefined {
  const { input } = use(ComposerCapabilities);
  const composer = useComposer();
  return input && { field: input, capture: composer.captureEditorFocusReturn };
}
