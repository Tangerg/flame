import type { Label, MessageKey } from "@/lib/i18n/index";
interface ComposerKeyContext {
  submit: () => void;
  event: KeyboardEvent;
}

export interface ComposerKeyBindingSpec {
  key: string;
  description?: MessageKey;
  /** Omit the handler to keep the editor's built-in behavior for this key. */
  handler?: (ctx: ComposerKeyContext) => boolean | void;
}

export interface SlashCommandContext {
  args: string;
  hasAttachments: boolean;
  accept(): void;
}

export type SlashCommandHandler = (context: SlashCommandContext) => void | Promise<void>;
export type SlashCommandSpec = (
  { description: Label; run?: never } | { description?: Label; run: SlashCommandHandler }
) & {
  /** The name with its slash. */
  command: string;
  // Usable with no prior conversation; an empty Session may offer it as a start.
  starter?: boolean;
  // Starting work takes a Session, so a draft becomes one before the command runs.
  startsWork?: (args: string) => boolean;
};
