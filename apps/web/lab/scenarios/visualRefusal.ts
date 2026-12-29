import type {
  CommandLookup,
  PluginFailure,
  PROBLEM_CODES,
  Source,
} from "@flame/runtime-client/wire";

/** A recorded response throws this to answer with a refusal instead of a result. */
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

/** Answers for one plugin's backend, whose refusals carry its own codes. */
export const visualPluginRefusal =
  (source: Source) =>
  (code: string, message: string, operation: string): never => {
    throw new VisualRefusal("plugin_refused", message, true, { code, message, operation, source });
  };

/**
 * The command took effect, but the client never hears of it until it looks the command up.
 * Without a value the lookup cannot tell either what became of it.
 */
export class VisualLostReply extends Error {
  static checking(value: unknown) {
    let attempt = 0;
    return new VisualLostReply(value, async (key) => {
      switch (++attempt) {
        case 1:
          throw new VisualRefusal("internal", "The lookup failed.");
        case 2:
          return { key, state: "processing" };
        default:
          await new Promise((resolve) => setTimeout(resolve, 1500));
          return undefined;
      }
    });
  }

  constructor(
    readonly value?: unknown,
    readonly beforeResult?: (key: string) => Promise<CommandLookup | undefined>,
  ) {
    super("The connection closed before the command was answered.");
  }
}
