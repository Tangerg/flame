import type {
  Block,
  ItemBody,
  SessionModel,
  Value,
} from "@flame/runtime-client/wire";
import { isJSONObject, stringifyJSON } from "@frame/sdk/json";

export function blockText(block: Block) {
  switch (block.kind) {
    case "text":
    case "excerpt":
      return block.text;
    case "restricted":
      return "";
    case "link":
      return `${block.label} ${block.url}`;
    default:
      return block.label ?? block.content.name ?? block.content.mediaType;
  }
}

export const modelName = ({ provider, model }: SessionModel) =>
  `${provider}/${model}`;

// Runtime names the reviewed path or command. For other tools it repeats the name.
export function toolTarget(body: Extract<ItemBody, { type: "tool" }>) {
  if (body.target !== body.tool.name) return body.target;
  if (!isJSONObject(body.arguments)) return "";
  return Object.entries(body.arguments)
    .map(
      ([name, value]) =>
        `${name}: ${typeof value === "string" ? value : stringifyJSON(value)}`,
    )
    .join(", ");
}

export const answerText = ({ chosen = [], text }: Value) =>
  [...chosen, ...(text ? [text] : [])].join(", ");

export function itemText(body: ItemBody): string {
  switch (body.type) {
    case "message":
      return body.blocks.map(blockText).join(" ");
    case "tool":
      return toolTarget(body);
    case "question":
      return body.fields.map(({ prompt }) => prompt).join("\n");
    case "planReview":
      return body.plan.steps.map(({ description }) => description).join("\n");
    case "compaction":
      return body.summary;
    case "deferred":
    case "restricted":
      return "";
  }
}
