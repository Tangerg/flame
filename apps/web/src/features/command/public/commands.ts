import { type ClientCommandIntent } from "@flame/component-sdk";
import { type Label } from "@/lib/i18n/index";
import { normalizeHotkey } from "@tanstack/hotkeys";
import { defineExtensionPoint } from "@/extensions/contracts";

export type CommandMenuAction = () => void | Promise<void>;

export interface CommandSpec {
  id: string;
  label: Label;
  combo?: string;
  intent?: ClientCommandIntent;
  run: (...args: unknown[]) => void | Promise<void>;
  prepareForMenu?: () => CommandMenuAction | null;
}

type ShortcutHandler = (event: KeyboardEvent) => void;

export interface ShortcutSpec {
  key: string;
  handler: ShortcutHandler;
  description?: Label;
  allowInInputs?: boolean;
}

export const SHORTCUT = defineExtensionPoint<ShortcutSpec>({
  id: "flame.shortcut",
  keying: "single",
  keyOf: (s) => s.key,
  normalizeKey: normalizeHotkey,
});

export const COMMAND = defineExtensionPoint<CommandSpec>({
  id: "flame.command",
  keying: "single",
});
