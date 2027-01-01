import {
  RpcError,
  RpcTransportError,
  OperationFailure,
  type Block,
} from "@flame/runtime-client";
import type { SessionComponentContext } from "@flame/component-sdk";
import { imageSizeFromBytes } from "@flame/ui";
import { earlierItems } from "./recordedItems";

const sourcePattern = /^(input|output|tool:([a-zA-Z0-9_.-]+)):([1-9][0-9]*)$/;
const raster = new Set(["image/png", "image/jpeg", "image/webp"]);
// Match the attachment ceiling and apply the same budget to decoded RGBA.
const imageBytes = 64 * 1024 * 1024;

async function readBytes(
  context: SessionComponentContext,
  source: string,
  signal: AbortSignal,
) {
  const match = sourcePattern.exec(source);
  if (!match) return;
  const [, scope, tool, index] = match;
  const position = Number(index) - 1;
  const kind =
    scope === "input" ? "user" : scope === "output" ? "assistant" : "tool";
  for await (const body of earlierItems(context, kind, signal)) {
    let blocks: readonly Block[];
    if (body.type === "message") {
      if (kind === "user" && body.delivery?.disposition !== "applied") continue;
      blocks = body.blocks;
      if (!blocks.some((block) => block.kind === "image")) continue;
    } else if (
      body.type === "tool" &&
      !body.problem &&
      body.tool.name === tool
    ) {
      blocks = body.result ?? [];
    } else {
      continue;
    }
    const image = blocks.filter((block) => block.kind === "image")[position];
    if (
      !image ||
      !raster.has(image.content.mediaType) ||
      Number(image.content.bytes) > imageBytes
    ) {
      return;
    }
    return {
      mime: image.content.mediaType,
      bytes: await context.runtime.content.read(image.content, signal),
    };
  }
}

/** Resolve an image from earlier session items within the component lifetime. */
export function imageReader(context: SessionComponentContext) {
  return (source: string, signal: AbortSignal) =>
    context
      .track(async (parent) => {
        const lifetime = AbortSignal.any([parent, signal]);
        const result = await readBytes(context, source, lifetime);
        if (
          !result ||
          lifetime.aborted ||
          result.bytes.byteLength > imageBytes
        ) {
          return;
        }
        const size = imageSizeFromBytes(result.bytes, result.mime);
        if (!size || size.width * size.height * 4 > imageBytes) return;
        const blob = new Blob([result.bytes], { type: result.mime });
        return { blob, ...size };
      })
      .catch((cause: unknown) => {
        if (
          cause instanceof RpcError ||
          cause instanceof RpcTransportError ||
          cause instanceof OperationFailure ||
          cause instanceof SyntaxError
        ) {
          return undefined;
        }
        throw cause;
      });
}
