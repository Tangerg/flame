import { contentDigest, type Transport } from "@flame/runtime-client";
import type { Block, Item, ItemPage, ListItemsRequest } from "@flame/runtime-client/wire";
import { createMemoryTransport } from "@flame/runtime-client/testing";
import { run } from "./agentSessionSnapshots";
import { COMPUTER_IMAGE_SAMPLES, createComputerFixtureImage } from "./computerFixtureImages";

export async function recordedImageTransport(): Promise<Transport> {
  const transport = createMemoryTransport();
  const at = "2026-07-31T08:00:00Z";
  const identity = {
    sessionId: "original-session",
    historyId: "original-history",
    runId: "original-run",
    createdAt: at,
    finishedAt: at,
    state: "settled",
    revision: "1",
  } as const;
  const [original, revised, capture] = COMPUTER_IMAGE_SAMPLES;
  const recordedRun = run("finished", {
    id: identity.runId,
    sessionId: identity.sessionId,
    historyId: identity.historyId,
    openingItemId: "input",
    createdAt: at,
    finishedAt: at,
    outcome: { kind: "completed" },
  });
  const media = new Map<string, Uint8Array<ArrayBuffer>>();
  const blocks: Block[] = [];
  for (const sample of [original, revised]) {
    const bytes = Uint8Array.fromBase64(createComputerFixtureImage(sample));
    media.set(sample.id, bytes);
    blocks.push({
      kind: "image",
      content: {
        ref: sample.id,
        sha256: await contentDigest(bytes),
        bytes: String(bytes.length),
        purpose: "attachment",
        mediaType: "image/png",
      },
    });
  }
  const source = { kind: "bytes", bytes: createComputerFixtureImage(capture) };
  const result = new TextEncoder().encode(
    JSON.stringify({
      content: [
        { kind: "media", media: { mime: "image/png", source } },
        { kind: "media", media: { mime: "image/jpeg", source } },
      ],
    }),
  );
  media.set("capture-result", result);
  const origin: Item = {
    ...identity,
    id: "original-item",
    ordinal: "3",
    kind: "assistant",
    body: { type: "message", blocks: [], phase: "final" },
  };
  const items: Item[] = [
    {
      ...identity,
      kind: "user",
      id: "input",
      ordinal: "1",
      body: {
        type: "message",
        blocks,
        delivery: {
          userItemId: "input",
          origin: "opening",
          acceptedAt: at,
          sequence: "1",
          rootRunId: identity.runId,
          disposition: "applied",
          observation: "included",
        },
      },
    },
    {
      ...identity,
      kind: "tool",
      id: "picture",
      ordinal: "2",
      body: {
        type: "tool",
        tool: {
          origin: "mcp",
          name: "capture",
          fingerprint: "1".repeat(64),
          server: "lab",
        },
        title: "Capture",
        target: "Lab",
        childIds: [],
        effects: [],
        resultRef: {
          ref: "capture-result",
          sha256: await contentDigest(result),
          bytes: String(result.length),
          purpose: "result",
          mediaType: "application/json",
        },
      },
    },
    origin,
    { ...origin, id: "later", ordinal: "4", body: { type: "message", blocks } },
  ];
  return {
    ...transport,
    content: {
      ...transport.content,
      async read({ ref }) {
        const bytes = media.get(ref);
        if (!bytes) throw new Error("missing fixture image");
        return bytes;
      },
    },
    async send(request) {
      if (request.method !== "items.get" && request.method !== "items.list") {
        throw new Error("unexpected image request: " + request.method);
      }
      let result: Item | ItemPage = origin;
      if (request.method === "items.list") {
        const { kind } = request.params as ListItemsRequest;
        const page = items.filter((item) => !kind || kind.includes(item.kind)).reverse();
        result = { items: page, inputs: [], runs: page.length ? [recordedRun] : [] };
      }
      transport.inject({ jsonrpc: "2.0", id: request.id, result });
      transport.endStream(request.id);
    },
  };
}
