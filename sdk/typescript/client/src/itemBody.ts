import { parseJSON } from "@frame/sdk/json";
import { protocolViolation, RpcProtocolError } from "./errors";
import type {
  CommandResult,
  Content,
  ItemBody,
  PatchResult,
  ReleaseID,
  ResultRecord,
  SearchResult,
  ToolID,
} from "./generated/wire.generated";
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
    throw protocolViolation(
      "deferred item",
      "/type",
      "an item body cannot defer its content again",
    );
  }
  return resolved;
}

/** A plugin Tool belongs to the release that offered it, even after an update. */
export function matchesPluginTool(tool: ToolID, source: ReleaseID, name: string): boolean {
  return (
    tool.origin === "plugin" &&
    tool.installationId === source.installationId &&
    tool.fingerprint === source.release &&
    tool.name === name
  );
}

/** Read the tool's structured result from its inline value or retained content. */
export async function readToolResult(
  client: Reader,
  result: Extract<ItemBody, { type: "tool" }> | ResultRecord,
  signal?: AbortSignal,
) {
  const ref = "type" in result ? result.resultRef : result.content;
  return ref ? readJSON(client, ref, signal) : result.structured;
}

type ToolResults = {
  CommandResult: CommandResult;
  PatchResult: PatchResult;
  SearchResult: SearchResult;
};

/** Check a structured built-in result against its declared wire type before using its numbers. */
export function decodeToolResult<Type extends keyof ToolResults>(
  type: Type,
  value: unknown,
): ToolResults[Type] {
  const errors = validateWire(type, value);
  if (errors.length) throw new RpcProtocolError(type, errors);
  return projectWire(type, value) as ToolResults[Type];
}
