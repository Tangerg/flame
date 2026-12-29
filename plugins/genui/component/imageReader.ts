import {
  readToolResult,
  RpcError,
  RpcTransportError,
  OperationFailure,
} from "@flame/runtime-client";
import type { SessionComponentContext } from "@flame/component-sdk";
import { imageSizeFromBytes } from "@flame/ui";
import { isJSONObject } from "@frame/sdk/json";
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
    if (body.type === "message") {
      if (kind === "user" && body.delivery?.disposition !== "applied") continue;
      const images = body.blocks.filter((b) => b.kind === "image");
      if (!images.length) continue;
      const image = images[position];
      if (!image) return;
      const { content } = image;
      if (
        !raster.has(content.mediaType) ||
        Number(content.bytes) > imageBytes
      ) {
        return;
      }
      return {
        mime: content.mediaType,
        bytes: await context.runtime.content.read(content, signal),
      };
    }
    if (body.type !== "tool" || body.problem || body.tool.name !== tool) {
      continue;
    }
    if (body.resultRef && Number(body.resultRef.bytes) > imageBytes) return;
    const result = await readToolResult(context.runtime, body, signal);
    if (!isJSONObject(result) || !Array.isArray(result.content)) return;
    const media = result.content.flatMap((part) =>
      isJSONObject(part) &&
      part.kind === "media" &&
      isJSONObject(part.media) &&
      typeof part.media.mime === "string" &&
      part.media.mime.startsWith("image/")
        ? [part.media]
        : [],
    );
    const image = media[position];
    if (
      !image ||
      typeof image.mime !== "string" ||
      !raster.has(image.mime) ||
      !isJSONObject(image.source) ||
      image.source.kind !== "bytes"
    ) {
      return;
    }
    const data = image.source.bytes;
    if (
      typeof data !== "string" ||
      data.length > 4 * Math.ceil(imageBytes / 3)
    ) {
      return;
    }
    return {
      mime: image.mime,
      bytes: Uint8Array.fromBase64(data, { lastChunkHandling: "strict" }),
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
