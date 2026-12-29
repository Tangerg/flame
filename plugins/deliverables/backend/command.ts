import { originalCommand, type CallContext } from "@flame/backend-sdk";
import type { Author } from "../contracts/evidence";

/**
 * A change that somebody asked for. Whatever it creates is named after its
 * identity.
 */
export interface Command {
  readonly id: string;
  readonly at: string;
  readonly author: Author;
  readonly signal: AbortSignal;
}

export function commandOf(context: CallContext): Command {
  const { invocation, signal } = context;
  if (!invocation) {
    throw new Error("deliverables: a command requires its invocation");
  }
  return {
    id: originalCommand(context).id,
    at: new Date().toISOString(),
    author: { origin: invocation.origin, invocationId: invocation.id },
    signal,
  };
}
