import type { ComposerKeyBindingSpec, SlashCommandSpec } from "./types";
import { defineExtensionPoint } from "@/extensions/contracts";
import { normalizeHotkey } from "@tanstack/hotkeys";
import type { ContributionEntry } from "dougong";
import { contributionsTo, useContributions } from "@/extensions/kernel";
import type { Label } from "@/lib/i18n/index";
export const SLASH_COMMAND = defineExtensionPoint<SlashCommandSpec>({
  id: "flame.composer.slashCommand",
  keying: "multi",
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

type SlashCommandEntry = ContributionEntry<SlashCommandSpec>;

// Text for the model, such as the name of a project's skill, never replaces a
// command that acts.
function oneForEachName(entries: readonly SlashCommandEntry[]) {
  const commands = new Map<string, SlashCommandEntry>();
  for (const entry of entries) {
    const { command, run } = entry.value;
    if (!run && commands.get(command)?.value.run) continue;
    commands.set(command, entry);
  }
  return commands;
}

function offered(
  entries: readonly SlashCommandEntry[],
  wanted: (command: SlashCommandSpec) => boolean,
): readonly SlashCommandSuggestion[] {
  // What acts comes before text for the model. The names order both, whoever registers first.
  const commands = Array.from(oneForEachName(entries).values(), ({ value }) => value).sort(
    (a, b) => Number(!a.run) - Number(!b.run) || a.command.localeCompare(b.command),
  );
  return commands.flatMap((value) => {
    const { command, description } = value;
    return description && wanted(value) ? [{ command, description }] : [];
  });
}

export function useSlashCommandSuggestions(): readonly SlashCommandSuggestion[] {
  const entries = useContributions(SLASH_COMMAND);
  return offered(entries, () => true);
}

export function useSlashCommandStarters(): readonly SlashCommandSuggestion[] {
  const entries = useContributions(SLASH_COMMAND);
  return offered(entries, ({ starter }) => starter === true);
}

export function lookupSlashCommand(command: string): SlashCommandEntry | undefined {
  return oneForEachName(contributionsTo(SLASH_COMMAND).get()).get(command);
}
