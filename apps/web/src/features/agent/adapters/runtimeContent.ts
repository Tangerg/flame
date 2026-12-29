import { parseJSON } from "@frame/sdk/json";
import { validateWire } from "@flame/runtime-client/validation";
import {
  RpcProtocolError,
  type Item,
  type Block,
  type Content,
  type ItemBody,
} from "@flame/runtime-client";
import type { FlameClient, InputBlock } from "@flame/runtime-client";
import type { DraftPart } from "@/features/agent/public/contentBlock";

function attachmentName(label: string) {
  const clean = label.replace(/[\\/:]|\p{Cc}/gu, "_").trim();
  if (!clean || clean === "." || clean === "..") return "reference.txt";
  const encoded = new TextEncoder();
  const length = encoded.encodeInto(clean, new Uint8Array(255)).read;
  return clean.slice(0, length);
}

export async function stageInput(
  client: FlameClient,
  draft: readonly DraftPart[],
  signal?: AbortSignal,
): Promise<InputBlock[]> {
  const input: InputBlock[] = [];
  for (const part of draft) {
    signal?.throwIfAborted();
    if (part.kind === "text") {
      if (part.text.trim()) input.push({ kind: "text", text: part.text });
      continue;
    }
    const source =
      part.kind === "reference"
        ? {
            mediaType: `text/plain; charset=utf-8; title*=utf-8''${encodeURIComponent(part.label).replaceAll("'", "%27")}`,
            name: attachmentName(part.label),
            data: new TextEncoder().encode(part.text),
          }
        : part.kind === "image"
          ? { mediaType: part.mime, data: Uint8Array.fromBase64(part.data) }
          : {
              mediaType: part.content.mediaType,
              name: part.content.name,
              data:
                part.data === undefined
                  ? await client.content.read(part.content, signal)
                  : Uint8Array.fromBase64(part.data),
            };
    const { value } = await client.content.stage({ purpose: "attachment", ...source }, signal);
    const { ref, sha256 } = value;
    input.push(
      part.kind === "image"
        ? { kind: "image", ref, sha256, ...(part.label ? { alt: part.label } : {}) }
        : { kind: "attachment", ref, sha256 },
    );
  }
  if (!input.length) throw new Error("the draft has no content");
  return input;
}

export function pendingInput(input: InputBlock[]): DraftPart[] {
  return input.map((block) =>
    block.kind === "text"
      ? block
      : {
          kind: "reference",
          label: block.kind === "image" && block.alt ? block.alt : block.kind,
          text: block.sha256,
        },
  );
}

async function readText(client: FlameClient, content: Content, signal?: AbortSignal) {
  return new TextDecoder("utf-8", { fatal: true }).decode(
    await client.content.read(content, signal),
  );
}

async function resolveBody(client: FlameClient, item: Item, signal?: AbortSignal): Promise<Item> {
  let body = item.body;
  if (body.type === "deferred") {
    const raw = parseJSON(await readText(client, body.content, signal));
    const errors = validateWire("ItemBody", raw);
    if (errors.length) throw new RpcProtocolError("deferred item", errors);
    body = raw as ItemBody;
    if (body.type === "deferred") throw new Error("deferred item did not resolve");
  }
  if (body.type === "tool" && body.resultRef) {
    body = { ...body, structured: parseJSON(await readText(client, body.resultRef, signal)) };
  }
  if (body.type === "message" || body.type === "tool") {
    const blocks = body.type === "message" ? body.blocks : body.result;
    if (blocks?.some((block) => block.kind === "excerpt")) {
      const full: Block[] = [];
      for (const block of blocks)
        full.push(
          block.kind === "excerpt"
            ? { kind: "text", text: await readText(client, block.content, signal) }
            : block,
        );
      body = body.type === "message" ? { ...body, blocks: full } : { ...body, result: full };
    }
  }
  return body === item.body ? item : { ...item, body };
}

export type MediaPart = Exclude<DraftPart, { kind: "text" }>;

async function readMedia(
  client: FlameClient,
  block: Extract<Block, { kind: "image" | "attachment" }>,
  signal?: AbortSignal,
): Promise<MediaPart> {
  const { content } = block;
  if (block.kind === "image") {
    const data = (await client.content.read(content, signal)).toBase64();
    return {
      kind: "image",
      mime: content.mediaType,
      data,
      ...(block.label ? { label: block.label } : {}),
    };
  }
  const label = block.label ?? content.name ?? content.mediaType;
  if (block.label && content.mediaType.split(";", 1)[0] === "text/plain") {
    return { kind: "reference", label, text: await readText(client, content, signal) };
  }
  return { kind: "attachment", label, content };
}

async function loadMedia(client: FlameClient, blocks: readonly Block[], signal?: AbortSignal) {
  const parts = new Map<string, MediaPart>();
  for (const block of blocks) {
    if ((block.kind === "image" || block.kind === "attachment") && !parts.has(block.content.ref)) {
      parts.set(block.content.ref, await readMedia(client, block, signal));
    }
  }
  return parts;
}

/** What the records of a view refer to. It is read once, as a view keeps the object of a record until the record changes. */
export class RecordedContents {
  readonly #items = new WeakMap<Item, Item>();
  readonly #media = new WeakMap<readonly Block[], ReadonlyMap<string, MediaPart>>();

  async item(client: FlameClient, item: Item, signal?: AbortSignal): Promise<Item> {
    const known = this.#items.get(item);
    if (known) return known;
    const resolved = await resolveBody(client, item, signal);
    this.#items.set(item, resolved);
    return resolved;
  }

  async media(client: FlameClient, blocks: readonly Block[], signal?: AbortSignal) {
    const known = this.#media.get(blocks);
    if (known) return known;
    const parts = await loadMedia(client, blocks, signal);
    this.#media.set(blocks, parts);
    return parts;
  }
}

async function draftPart(
  client: FlameClient,
  block: Block,
  signal?: AbortSignal,
): Promise<DraftPart> {
  switch (block.kind) {
    case "text":
      return block;
    case "image":
    case "attachment": {
      const part = await readMedia(client, block, signal);
      if (part.kind === "attachment")
        part.data = (await client.content.read(part.content, signal)).toBase64();
      return part;
    }
    case "link":
      return { kind: "reference", label: block.label, text: block.url };
    case "excerpt":
      return { kind: "text", text: await readText(client, block.content, signal) };
    case "restricted":
      throw new Error("the original input cannot be read");
  }
}

export async function openingDraft(client: FlameClient, blocks: Block[], signal?: AbortSignal) {
  const parts: DraftPart[] = [];
  for (const block of blocks) parts.push(await draftPart(client, block, signal));
  return parts;
}
