import type { CapturedInteraction, InteractionInput } from "@flame/component-sdk";
import { parseJSON } from "@frame/sdk/json";
import { writtenText } from "./contentBlock";
import type { Message } from "./sessionView";

const ACTION = "Action: ";
const PAYLOAD = "Form payload (JSON):";
const ASSISTANT = "Assistant block interaction";
const TOOL = "Tool result interaction";
const RUN = "Source Run: ";
const ITEM = "Source Item: ";
const BLOCK = "Source block: ";

export function interactionText(
  { action, payloadJSON }: InteractionInput,
  { runId, itemId, blockId }: CapturedInteraction["source"],
) {
  if (!action.trim()) throw new Error("interaction action is empty");
  parseJSON(payloadJSON);
  return [
    ACTION + JSON.stringify(action),
    PAYLOAD,
    payloadJSON,
    "",
    blockId ? ASSISTANT : TOOL,
    RUN + JSON.stringify(runId),
    ITEM + JSON.stringify(itemId),
    ...(blockId ? [BLOCK + JSON.stringify(blockId)] : []),
  ].join("\n");
}

function field(line: string | undefined, prefix: string) {
  if (!line?.startsWith(prefix)) return;
  const text = line.slice(prefix.length);
  const value = parseJSON(text);
  if (typeof value === "string" && value.trim() && JSON.stringify(value) === text) return value;
}

export function submittedInteraction({ role, blocks }: Pick<Message, "role" | "blocks">) {
  const [block] = blocks;
  if (role !== "user" || blocks.length !== 1 || block?.kind !== "text") return;
  const text = writtenText(block);
  if (!text?.startsWith(ACTION)) return;
  const line = text.indexOf("\n");
  const start = line + 1 + PAYLOAD.length + 1;
  const end = text.lastIndexOf("\n\n");
  if (line < 0 || !text.startsWith(PAYLOAD + "\n", line + 1) || end < start) return;
  const source = text.slice(end + 2).split("\n");
  try {
    if (source[0] === ASSISTANT) {
      if (source.length !== 4 || !field(source[3], BLOCK)) return;
    } else if (source[0] !== TOOL || source.length !== 3) {
      return;
    }
    if (!field(source[1], RUN) || !field(source[2], ITEM)) return;
    const action = field(text.slice(0, line), ACTION);
    if (!action) return;
    return { action, payload: parseJSON(text.slice(start, end)), text, itemId: block.itemId };
  } catch (error) {
    if (!(error instanceof SyntaxError || error instanceof RangeError)) throw error;
  }
}
