import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { InMemoryTransport } from "@modelcontextprotocol/sdk/inMemory.js";
import { Backend, PROTOCOL } from "@flame/backend-sdk/mcp";
import wire from "@flame/backend-sdk/mcp/protocol";
import { z } from "zod";
import { expect, it } from "vitest";

async function serve(setup: Parameters<Backend["onSetup"]>[0]) {
  const backend = new Backend({ name: "lifecycle", version: "1" });
  backend.onSetup(setup);
  backend.tool({ name: "reject", inputSchema: { type: "object" } }, () => {
    throw new Error("request failed");
  });
  const [server, caller] = InMemoryTransport.createLinkedPair();
  const service = Promise.allSettled([backend.serve(server)]);
  const client = new Client({ name: "caller", version: "1" });
  await client.connect(caller);
  for (const [method, params] of [
    [wire.constants.setupMethod, { contributions: [] }],
    [wire.constants.activateMethod, {}],
  ] as const) {
    await client.request(
      { method, params: { protocol: PROTOCOL, ...params } },
      z.object({ value: z.literal(true) }),
    );
  }
  return { backend, client, service };
}

it.each([0, 31, 32])(
  "preserves cleanup diagnostics after %i handled request failures",
  async (count) => {
    const { backend, client, service } = await serve(({ defer }) => {
      defer(() => ({ status: "released", error: new Error("cleanup failed") }));
    });
    for (let i = 0; i < count; i++) {
      await expect(client.callTool({ name: "reject" })).rejects.toThrow(
        "outcome could not be confirmed",
      );
    }
    const outcome = {
      status: "released",
      failures: [{ phase: "cleanup", category: "exception" }],
      omittedFailures: 0,
    };
    await expect(backend.close()).rejects.toMatchObject({
      code: "close_failed",
      cause: outcome,
    });
    expect(await backend.wait()).toMatchObject(outcome);
    expect(await service).toMatchObject([
      { status: "rejected", reason: { errors: [{ code: "close_failed" }] } },
    ]);
  },
);

it("retains truncated owned diagnostics and waits for original release proof", async () => {
  let confirm!: () => void;
  const { backend, service } = await serve(async ({ lifetime, defer }) => {
    for (let i = 0; i < 33; i++) {
      await lifetime
        .run(() => {
          throw new Error("background task failed");
        })
        .catch(() => {});
    }
    const resource = defer(() => ({ status: "unconfirmed" }));
    confirm = () => resource.confirmReleased("resource exited");
  });
  await expect(backend.close()).rejects.toMatchObject({
    code: "close_unconfirmed",
    cause: { status: "unconfirmed" },
  });
  confirm();
  expect(await backend.wait()).toMatchObject({
    status: "released",
    omittedFailures: 1,
  });
  await expect(backend.close()).rejects.toMatchObject({
    code: "close_failed",
    cause: { omittedFailures: 1 },
  });
  expect((await service)[0]?.status).toBe("rejected");
});
