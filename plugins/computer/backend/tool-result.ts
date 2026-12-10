import { MIMEType } from "node:util";
import {
  canonicalJSON,
  parseJSON,
  type ToolCitation,
  type ToolOutput,
  type ToolResult,
} from "@flame/backend-sdk";
import {
  CallToolResultSchema,
  type CallToolResult,
  type ContentBlock,
} from "@modelcontextprotocol/sdk/types.js";

type JSONRecord = Record<string, unknown>;

// Scope's portable content attributes and the original MCP content envelope,
// both carried in content metadata.
const PORTABLE_CONTENT_KEY = "scope/content";
const MCP_CONTENT_KEY = "mcp/content";
interface ToolMedia {
  mime?: string;
  source: { kind: "bytes"; bytes: string } | { kind: "uri"; uri: string };
  id?: string;
  name?: string;
  metadata: JSONRecord;
}
interface ToolContent {
  kind: "text" | "media";
  text?: string;
  media?: ToolMedia;
  metadata?: JSONRecord;
  citations?: ToolCitation[];
}

function record(value: unknown): JSONRecord {
  if (value === null || typeof value !== "object" || Array.isArray(value))
    throw new Error("computer: tool metadata must be an object");
  return value as JSONRecord;
}

function metadata(value: unknown): JSONRecord {
  const result = value === undefined ? {} : record(value);
  if (Object.keys(result).some((key) => !key))
    throw new Error("computer: tool metadata keys cannot be empty");
  return { ...result };
}

function fields(value: JSONRecord, allowed: string[]): void {
  if (Object.keys(value).some((key) => !allowed.includes(key)))
    throw new Error("computer: invalid portable tool content metadata");
}

function string(value: unknown): string {
  if (typeof value !== "string")
    throw new Error("computer: tool content string is invalid");
  return value;
}

function mime(value: string): string {
  new MIMEType(value);
  return value;
}

function absoluteURI(value: string): URL {
  if (
    !/^[A-Za-z][A-Za-z0-9+.-]*:/.test(value) ||
    /[\p{Cc}]/u.test(value) ||
    /%(?![A-Fa-f0-9]{2})/.test(value)
  )
    throw new Error("computer: tool media URI is invalid");
  const uri = new URL(value);
  if (!uri.host && !uri.pathname)
    throw new Error("computer: tool media requires an absolute target URI");
  return uri;
}

function bytes(value: string, mimeType?: string): ToolMedia {
  const encoded = value.replace(/[\r\n]/g, "");
  const padding = encoded.indexOf("=");
  if (
    !encoded ||
    encoded.length % 4 !== 0 ||
    /[^A-Za-z0-9+/=]/.test(encoded) ||
    (padding !== -1 && !["=", "=="].includes(encoded.slice(padding)))
  )
    throw new Error("computer: tool media requires nonempty standard base64");
  return {
    metadata: {},
    ...(mimeType ? { mime: mime(mimeType) } : {}),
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
  const target = string(source.value);
  if (
    !target ||
    target.trim() !== target ||
    !["uri", "reference"].includes(String(source.kind))
  )
    throw new Error("computer: tool citation source is invalid");
  if (source.kind === "uri") {
    absoluteURI(target);
    if (/\p{White_Space}/u.test(target))
      throw new Error("computer: tool citation URI contains whitespace");
  }
  const title = citation.title === undefined ? "" : string(citation.title);
  const quote = citation.quote === undefined ? "" : string(citation.quote);
  if (title.trim() !== title)
    throw new Error("computer: tool citation title has surrounding whitespace");
  return {
    source: source as ToolCitation["source"],
    ...(title ? { title } : {}),
    ...(quote ? { quote } : {}),
  };
}

function restorePortable(
  part: ToolContent,
  content: ContentBlock,
  meta: JSONRecord,
): void {
  if (!Object.hasOwn(meta, PORTABLE_CONTENT_KEY)) return;
  const portable = record(meta[PORTABLE_CONTENT_KEY]);
  fields(portable, [
    "metadata",
    "citations",
    "name",
    "media_id",
    "media_metadata",
  ]);
  delete meta[PORTABLE_CONTENT_KEY];
  const restored = metadata(portable.metadata);
  if (Object.hasOwn(restored, MCP_CONTENT_KEY))
    throw new Error("computer: portable metadata cannot nest an MCP envelope");
  if (Object.keys(restored).length) part.metadata = restored;
  restoreMedia(part, content, portable);
  restoreCitations(part, portable.citations);
}

function restoreMedia(
  part: ToolContent,
  content: ContentBlock,
  portable: JSONRecord,
): void {
  const name = portable.name === undefined ? "" : string(portable.name);
  const id = portable.media_id === undefined ? "" : string(portable.media_id);
  const mediaMetadata = metadata(portable.media_metadata);
  const hasMetadata = Object.keys(mediaMetadata).length > 0;
  if (!part.media) {
    if (name || id || hasMetadata)
      throw new Error("computer: text cannot carry portable media attributes");
    return;
  }
  if (name && content.type === "resource_link")
    throw new Error("computer: portable metadata cannot replace the link name");
  if (name) part.media.name = name;
  if (id) part.media.id = id;
  if (hasMetadata) part.media.metadata = mediaMetadata;
}

function restoreCitations(part: ToolContent, citations: unknown): void {
  if (citations === undefined) return;
  if (!Array.isArray(citations))
    throw new Error("computer: tool citations must be an array");
  if (!citations.length) return;
  if (part.kind !== "text")
    throw new Error("computer: citations require text content");
  part.citations = citations.map(portableCitation);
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
): ToolContent {
  absoluteURI(content.uri);
  if (content.title) envelope.title = content.title;
  if (content.description) envelope.description = content.description;
  if (content.size !== undefined) envelope.size = content.size;
  if (content.icons?.length)
    envelope.icons = content.icons.map((icon) => ({
      src: icon.src,
      ...(icon.mimeType ? { mimeType: icon.mimeType } : {}),
      ...(icon.sizes?.length ? { sizes: icon.sizes } : {}),
      ...(icon.theme ? { theme: icon.theme } : {}),
    }));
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
): ToolContent {
  const resource = content.resource;
  const text = Object.hasOwn(resource, "text");
  if (!resource.uri || text === Object.hasOwn(resource, "blob"))
    throw new Error(
      "computer: embedded resource requires one text or blob payload",
    );
  const origin: JSONRecord = { uri: resource.uri };
  const resourceMeta = metadata(resource._meta);
  if (Object.keys(resourceMeta).length) origin._meta = resourceMeta;
  envelope.resource = origin;
  if (!text)
    return {
      kind: "media",
      media: bytes(string(record(resource).blob), resource.mimeType),
    };
  const value = string(record(resource).text);
  if (!value)
    throw new Error("computer: embedded resource text cannot be empty");
  if (resource.mimeType) origin.mimeType = resource.mimeType;
  return { kind: "text", text: value };
}

function contentPart(content: ContentBlock, envelope: JSONRecord): ToolContent {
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

function projectContent(content: ContentBlock): ToolContent | undefined {
  const meta = metadata(content._meta);
  if (content.type === "text" && !content.text) {
    if (Object.keys(meta).length || content.annotations)
      throw new Error("computer: empty text cannot carry metadata");
    return undefined;
  }
  const envelope: JSONRecord = { type: content.type };
  if (content.annotations)
    envelope.annotations = annotationEnvelope(content.annotations);
  const part = contentPart(content, envelope);
  restorePortable(part, content, meta);
  if (content._meta !== undefined) envelope._meta = meta;
  // Only plain text with nothing else to carry round-trips without the
  // original MCP envelope.
  if (
    content.type !== "text" ||
    Object.keys(meta).length ||
    content.annotations
  )
    part.metadata = { ...part.metadata, [MCP_CONTENT_KEY]: envelope };
  return part;
}

export function admitToolResult(
  value: unknown,
): asserts value is CallToolResult {
  CallToolResultSchema.parse(value);
  const result = record(value);
  if (!Array.isArray(result.content) || result.resultType === "input_required")
    throw new Error("computer: a complete MCP tool result is required");
  canonicalJSON(value);
}

// Receipts retain the engine's admitted MCP result once; this is only its
// Scope Tool result projection.
export function toolResult(method: string, result: CallToolResult): ToolResult {
  return {
    output: projectToolOutput(method, result),
    ...(result.isError ? { isError: true } : {}),
  };
}

function projectToolOutput(method: string, result: CallToolResult): ToolOutput {
  admitToolResult(result);
  const detached = parseJSON(canonicalJSON(result)) as CallToolResult;
  const content = detached.content.flatMap((value) => {
    const projected = projectContent(value);
    return projected ? [projected] : [];
  });
  if (
    !content.length &&
    detached.structuredContent === undefined &&
    detached.isError
  )
    content.push({
      kind: "text",
      text: `mcp: tool ${JSON.stringify(method)} reported failure`,
    });
  return {
    ...(content.length ? { content } : {}),
    ...(Object.hasOwn(detached, "structuredContent")
      ? { details: detached.structuredContent }
      : {}),
  };
}
