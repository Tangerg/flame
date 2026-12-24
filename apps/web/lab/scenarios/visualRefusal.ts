import type { PluginFailure, PROBLEM_CODES } from "@flame/runtime-client/wire";

// A recorded response throws this to answer with a refusal instead of a result.
export class VisualRefusal extends Error {
  constructor(
    readonly code: keyof typeof PROBLEM_CODES,
    message: string,
    /** A Runtime sets this on a refused command. Without it the result stays unknown. */
    readonly recorded?: boolean,
    readonly plugin?: PluginFailure,
  ) {
    super(message);
  }
}

// The command took effect, but the client never hears of it until it looks the command up.
export class VisualLostReply extends Error {
  constructor(readonly value: unknown) {
    super("The connection closed before the command was answered.");
  }
}
