import { parseJSON } from "@frame/sdk/json";
import { protocolViolation, RpcProtocolError } from "./errors";
import type { Content, ItemBody } from "./generated/wire.generated";
import { projectWire, validateWire } from "./generated/wire.validate.generated";
import type { FlameClient } from "./sdk";

type Reader = { content: Pick<FlameClient["content"], "read"> };

async function readJSON(client: Reader, content: Content, signal?: AbortSignal) {
  const bytes = await client.content.read(content, signal);
  return parseJSON(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
}

/** Read the item once, validating stored JSON before exposing the inline body. */
export async function readItemBody(
  client: Reader,
  body: ItemBody,
  signal?: AbortSignal,
): Promise<Exclude<ItemBody, { type: "deferred" }>> {
  if (body.type !== "deferred") return body;
  const document = await readJSON(client, body.content, signal);
  const errors = validateWire("ItemBody", document);
  if (errors.length) throw new RpcProtocolError("deferred item", errors);
  const resolved = projectWire("ItemBody", document) as ItemBody;
  if (resolved.type === "deferred") {
    throw protocolViolation("deferred item", "/type", "an item body cannot defer its content again");
  }
  return resolved;
}

/** Read the tool's structured result from its inline value or retained content. */
export async function readToolResult(
  client: Reader,
  body: Extract<ItemBody, { type: "tool" }>,
  signal?: AbortSignal,
) {
  return body.resultRef ? readJSON(client, body.resultRef, signal) : body.structured;
}
