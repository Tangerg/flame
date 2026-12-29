import { Refusal, validName } from "@frame/sdk";
import { exactFields } from "@frame/sdk/node";

/** A retained reply is the original value or the original refusal. */
export type CommandReply =
  | { readonly value: unknown }
  | { readonly failure: { readonly code: string; readonly message: string } };

/**
 * What a backend retains for a command it admitted. An admitted command without
 * a reply has not ended.
 */
export interface RetainedCommand {
  readonly reply?: CommandReply;
}

export function failureReply({ code, message }: Refusal): CommandReply {
  return { failure: { code, message } };
}

export function admitReply(reply: unknown): CommandReply {
  if (reply === null || typeof reply !== "object") {
    throw new Error("plugin: invalid operation reply");
  }
  if (Object.hasOwn(reply, "failure")) {
    exactFields(reply, ["failure"]);
    exactFields(reply.failure, ["code", "message"]);
    const { code, message } = reply.failure;
    if (
      !validName(code) ||
      typeof message !== "string" ||
      !message.isWellFormed()
    ) {
      throw new Error("plugin: invalid refusal");
    }
    return { failure: { code, message } };
  }
  exactFields(reply, ["value"]);
  return { value: reply.value };
}

export function decodeReply(reply: CommandReply): unknown {
  if ("failure" in reply) {
    throw new Refusal(reply.failure.code, reply.failure.message);
  }
  return reply.value;
}
