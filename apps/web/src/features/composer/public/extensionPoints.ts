import {
  type ComposerKeyBindingSpec,
  type SlashCommandSpec,
} from "@/features/composer/public/types";
import { defineExtensionPoint } from "@/extensions/contracts";
import { normalizeHotkey } from "@tanstack/hotkeys";
import { useMemo } from "react";
import { useContributions } from "@/extensions/kernel";
import { lookupExtensionOwner } from "@/extensions/selectors/extensions";
import { type Label } from "@/lib/i18n/index";
export const SLASH_COMMAND = defineExtensionPoint<SlashCommandSpec>({
  id: "flame.composer.slashCommand",
  keying: "single",
  normalizeKey: (k) => (k.startsWith("/") ? k : `/${k}`),
});

export const COMPOSER_KEY_BINDING = defineExtensionPoint<ComposerKeyBindingSpec>({
  id: "flame.composer.keyBinding",
  keying: "single",
  keyOf: (s) => s.key,
  normalizeKey: normalizeHotkey,
});

export interface SlashCommandSuggestion {
  readonly command: string;
  readonly description: Label;
}

export function useSlashCommandSuggestions(): readonly SlashCommandSuggestion[] {
  const entries = useContributions(SLASH_COMMAND);
  return useMemo(
    () =>
      entries.flatMap(({ key, value: { description } }) =>
        description ? [{ command: key, description }] : [],
      ),
    [entries],
  );
}

export function useSlashCommandStarters() {
  const entries = useContributions(SLASH_COMMAND);
  return useMemo(
    () =>
      entries.flatMap(({ key, value: { description, starter } }) =>
        description && starter ? [{ command: key, description }] : [],
      ),
    [entries],
  );
}

export function lookupSlashCommandOwner(cmd: string): string | undefined {
  return lookupExtensionOwner(SLASH_COMMAND, cmd);
}
