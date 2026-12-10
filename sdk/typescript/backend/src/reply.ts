import { Refusal } from "@frame/sdk";
import { exactFields } from "@frame/sdk/node";

// Frame's refusal of a command identity reused for another request.
export const commandConflictCode = "command_conflict";

// A retained reply is the original value or the original refusal, the same
// envelope the Go SDK's EncodeReply writes.
export function decodeReply(value: unknown): unknown {
  if (value === null || typeof value !== "object")
    throw new Error("plugin: invalid operation reply");
  if (Object.hasOwn(value, "failure")) {
    exactFields(value, ["failure"]);
    exactFields(value.failure, ["code", "message"]);
    if (
      typeof value.failure.code !== "string" ||
      typeof value.failure.message !== "string"
    )
      throw new Error("plugin: invalid refusal");
    throw new Refusal(value.failure.code, value.failure.message);
  }
  exactFields(value, ["value"]);
  return value.value;
}
