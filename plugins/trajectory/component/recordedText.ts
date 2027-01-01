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

type ToolBody = Extract<ItemBody, { type: "tool" }>;

export const toolInput = (body: ToolBody) =>
  body.editedArguments ?? body.arguments;

// Runtime names the reviewed path or command. For other tools it repeats the name.
export function toolTarget(body: ToolBody) {
  if (body.target !== body.tool.name) return body.target;
  // A patch has no single target. Its receipt names the files it changed.
  if (
    body.tool.origin === "builtin" &&
    body.tool.name === "apply_patch" &&
    isJSONObject(body.structured)
  ) {
    const { changes } = body.structured;
    if (Array.isArray(changes) && changes.length) {
      const paths = changes.map((file) => isJSONObject(file) && file.path);
      if (paths.every((path) => typeof path === "string" && path)) {
        return paths.join(", ");
      }
    }
  }
  const input = toolInput(body);
  if (!isJSONObject(input)) return "";
  return Object.entries(input)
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
