import type {
  ToolBlock,
  ToolCitation,
  ToolMedia,
  ToolResult,
} from "@flame/backend-sdk";
import {
  CallToolResultSchema,
  type CallToolResult,
  type ContentBlock as SDKContentBlock,
} from "@modelcontextprotocol/sdk/types.js";
import { isJSONObject, type JSONNumber } from "@frame/sdk/json";
import { compileSchema } from "@frame/sdk/node";
import { z } from "zod";
import { portableSchema } from "../contracts/schema";

type JSONRecord = Record<string, unknown>;
type Exact<T> = T extends number
  ? JSONNumber
  : T extends object
    ? { [K in keyof T]: Exact<T[K]> }
    : T;
type ContentBlock = Exact<SDKContentBlock>;
export type OriginalToolResult = Exact<CallToolResult>;

// Validate the original envelope before Zod can supply a missing content array,
// round a number or strip an extension needed when the receipt is read back.
const complete = compileSchema({
  allOf: [
    portableSchema(CallToolResultSchema, "input"),
    {
      required: ["content"],
      properties: {
        resultType: { const: "complete" },
        inputRequests: false,
        requestState: false,
      },
    },
  ],
});

export const originalToolResult = z.custom<OriginalToolResult>((value) => {
  complete(value);
  return true;
});

// Scope's portable content attributes and the original MCP content envelope,
// both carried in content metadata.
const PORTABLE_CONTENT_KEY = "scope/content";
const MCP_CONTENT_KEY = "mcp/content";

function record(value: unknown): JSONRecord {
  if (!isJSONObject(value)) {
    throw new Error("computer: tool metadata must be an object");
  }
  return value;
}

function metadata(value: unknown): JSONRecord {
  const result = value === undefined ? {} : record(value);
  if (Object.keys(result).some((key) => !key)) {
    throw new Error("computer: tool metadata keys cannot be empty");
  }
  return { ...result };
}

function fields(value: JSONRecord, allowed: string[]): void {
  if (Object.keys(value).some((key) => !allowed.includes(key))) {
    throw new Error("computer: invalid portable tool content metadata");
  }
}

function string(value: unknown): string {
  if (typeof value !== "string") {
    throw new Error("computer: tool content string is invalid");
  }
  return value;
}

const absoluteURI = compileSchema({ type: "string", format: "resource-uri" });
const mediaType = compileSchema({ type: "string", format: "media-type" });
const inlineBytes = compileSchema({
  type: "string",
  format: "base64",
  minLength: 1,
});
const linkSize = compileSchema({
  type: "integer",
  minimum: -9223372036854775808n,
  maximum: 9223372036854775807n,
});

function mime(value: string): string {
  mediaType(value);
  return value;
}

function bytes(value: string, mimeType?: string): ToolMedia {
  // MCP permits wrapped base64. JSON byte strings have no line breaks.
  const encoded = value.replace(/[\r\n]/g, "");
  inlineBytes(encoded);
  return {
    metadata: {},
    ...(mimeType ? { mime: mimeType } : {}),
    source: {
      kind: "bytes",
      bytes: Buffer.from(encoded, "base64").toString("base64"),
    },
  };
}

function portableCitation(value: unknown): ToolCitation {
  const citation = record(value);
  fields(citation, ["source", "title", "quote"]);
  const source = record(citation.source);
  fields(source, ["kind", "value"]);
  const kind = source.kind;
  const target = string(source.value);
  if (
    !target ||
    /^\p{White_Space}|\p{White_Space}$/u.test(target) ||
    (kind !== "uri" && kind !== "reference")
  ) {
    throw new Error("computer: tool citation source is invalid");
  }
  if (kind === "uri") absoluteURI(target);
  const title = citation.title === undefined ? "" : string(citation.title);
  const quote = citation.quote === undefined ? "" : string(citation.quote);
  if (/^\p{White_Space}|\p{White_Space}$/u.test(title)) {
    throw new Error("computer: tool citation title has surrounding whitespace");
  }
  return {
    source: { kind, value: target },
    ...(title ? { title } : {}),
    ...(quote ? { quote } : {}),
  };
}

function restorePortable(
  part: ToolBlock,
  content: ContentBlock,
  meta: JSONRecord,
): ToolBlock {
  if (!Object.hasOwn(meta, PORTABLE_CONTENT_KEY)) return part;
  const portable = record(meta[PORTABLE_CONTENT_KEY]);
  fields(portable, [
    "metadata",
    "citations",
    "name",
    "media_id",
    "media_metadata",
  ]);
  delete meta[PORTABLE_CONTENT_KEY];
  const restored =
    portable.metadata == null ? undefined : metadata(portable.metadata);
  if (restored && Object.hasOwn(restored, MCP_CONTENT_KEY)) {
    throw new Error("computer: portable metadata cannot nest an MCP envelope");
  }
  const attributes = restored ? { metadata: restored } : {};
  const name = portable.name === undefined ? "" : string(portable.name);
  const id = portable.media_id === undefined ? "" : string(portable.media_id);
  const mediaMetadata = metadata(portable.media_metadata ?? {});
  const citations = portable.citations;
  if (citations !== undefined && !Array.isArray(citations)) {
    throw new Error("computer: tool citations must be an array");
  }
  if (part.kind === "text") {
    if (name || id || Object.keys(mediaMetadata).length) {
      throw new Error("computer: text cannot carry portable media attributes");
    }
    return {
      ...part,
      ...attributes,
      ...(citations?.length
        ? { citations: citations.map(portableCitation) }
        : {}),
    };
  }
  if (citations?.length) {
    throw new Error("computer: citations require text content");
  }
  if (name && content.type === "resource_link") {
    throw new Error("computer: portable metadata cannot replace the link name");
  }
  return {
    ...part,
    ...attributes,
    media: {
      ...part.media,
      ...(name ? { name } : {}),
      ...(id ? { id } : {}),
      metadata: mediaMetadata,
    },
  };
}

type ContentOf<T extends ContentBlock["type"]> = Extract<
  ContentBlock,
  { type: T }
>;

function annotationEnvelope(
  annotation: NonNullable<ContentBlock["annotations"]>,
): JSONRecord {
  return {
    ...(annotation.audience?.length ? { audience: annotation.audience } : {}),
    ...(annotation.lastModified
      ? { lastModified: annotation.lastModified }
      : {}),
    ...(annotation.priority !== undefined
      ? { priority: annotation.priority }
      : {}),
  };
}

function resourceLinkPart(
  content: ContentOf<"resource_link">,
  envelope: JSONRecord,
): ToolBlock {
  absoluteURI(content.uri);
  if (content.title) envelope.title = content.title;
  if (content.description) envelope.description = content.description;
  if (content.size !== undefined) {
    linkSize(content.size);
    envelope.size = content.size;
  }
  if (content.icons?.length) {
    envelope.icons = content.icons.map((icon) => ({
      src: icon.src,
      ...(icon.mimeType ? { mimeType: icon.mimeType } : {}),
      ...(icon.sizes?.length ? { sizes: icon.sizes } : {}),
      ...(icon.theme ? { theme: icon.theme } : {}),
    }));
  }
  return {
    kind: "media",
    media: {
      metadata: {},
      ...(content.mimeType ? { mime: mime(content.mimeType) } : {}),
      source: { kind: "uri", uri: content.uri },
      ...(content.name ? { name: content.name } : {}),
    },
  };
}

function embeddedResourcePart(
  content: ContentOf<"resource">,
  envelope: JSONRecord,
): ToolBlock {
  const resource = content.resource;
  const text = Object.hasOwn(resource, "text");
  absoluteURI(resource.uri);
  if (text === Object.hasOwn(resource, "blob")) {
    throw new Error(
      "computer: embedded resource requires one text or blob payload",
    );
  }
  const mimeType = resource.mimeType ? mime(resource.mimeType) : undefined;
  const origin: JSONRecord = { uri: resource.uri };
  const resourceMeta = metadata(resource._meta);
  if (resource._meta !== undefined) origin._meta = resourceMeta;
  envelope.resource = origin;
  if (!text) {
    return {
      kind: "media",
      media: bytes(string(record(resource).blob), mimeType),
    };
  }
  const value = string(record(resource).text);
  if (!value) {
    throw new Error("computer: embedded resource text cannot be empty");
  }
  if (mimeType) origin.mimeType = mimeType;
  return { kind: "text", text: value };
}

function contentPart(content: ContentBlock, envelope: JSONRecord): ToolBlock {
  switch (content.type) {
    case "text":
      return { kind: "text", text: content.text };
    case "image":
    case "audio":
      return {
        kind: "media",
        media: bytes(content.data, mime(content.mimeType)),
      };
    case "resource_link":
      return resourceLinkPart(content, envelope);
    case "resource":
      return embeddedResourcePart(content, envelope);
  }
}

function projectContent(content: ContentBlock): ToolBlock | undefined {
  const meta = metadata(content._meta);
  if (content.type === "text" && !content.text) {
    if (Object.keys(meta).length || content.annotations) {
      throw new Error("computer: empty text cannot carry metadata");
    }
    return undefined;
  }
  const envelope: JSONRecord = { type: content.type };
  if (content.annotations) {
    envelope.annotations = annotationEnvelope(content.annotations);
  }
  const part = restorePortable(contentPart(content, envelope), content, meta);
  if (content._meta !== undefined) envelope._meta = meta;
  // Only plain text with nothing else to carry round-trips without the
  // original MCP envelope.
  if (
    content.type !== "text" ||
    Object.keys(meta).length ||
    content.annotations
  ) {
    return {
      ...part,
      metadata: { ...part.metadata, [MCP_CONTENT_KEY]: envelope },
    };
  }
  return part;
}

/**
 * An operation that ended without a readable result still performed the actions
 * that came before.
 */
export function lostResult(reason: string): OriginalToolResult {
  return {
    content: [
      {
        type: "text",
        text: `${reason} Actions it already performed remain. Read computer_context and inspect the current state before repeating any.`,
      },
    ],
    isError: true,
  };
}

export function deliverable(result: OriginalToolResult): OriginalToolResult {
  try {
    toolResult(result);
    return result;
  } catch {
    return lostResult("The operation ended, but its result is unreadable.");
  }
}

export function toolResult(value: unknown): ToolResult {
  const result = originalToolResult.parse(value);
  const content = result.content.flatMap((value) => {
    const projected = projectContent(value);
    return projected ? [projected] : [];
  });
  return {
    output: {
      ...(content.length ? { content } : {}),
      ...(Object.hasOwn(result, "structuredContent")
        ? { details: result.structuredContent }
        : {}),
    },
    ...(result.isError ? { failureKind: "failed" } : {}),
  };
}
