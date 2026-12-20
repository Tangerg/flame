import { once } from "node:events";
import { request } from "node:http";
import { createConnection } from "node:net";
import { RpcStreamError } from "@flame/runtime-client";
import {
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  PROTOCOL_VERSION,
  RPC_HTTP,
} from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { watchCatalog, within } from "./observation";

describe("Runtime process shutdown over HTTP", () => {
  const fixture = useRuntimeFixture("http-drain", { packages: [] });

  it("drains subscriptions and incomplete HTTP requests", async () => {
    const { events } = await watchCatalog(fixture.client, {
      topics: [{ name: "tasks" }],
    });
    const url = new URL(fixture.baseUrl);
    const socket = createConnection({ host: url.hostname, port: Number(url.port) });
    const closed = once(socket, "close");
    void closed.catch(() => {});
    const body = JSON.stringify({
      jsonrpc: "2.0",
      id: "shutdown",
      method: "runtime.describe",
      params: {},
    });
    const upload = request(new URL(HTTP_ENDPOINTS.rpc.path, url), {
      method: HTTP_ENDPOINTS.rpc.method,
      headers: {
        Authorization: "Bearer " + fixture.localToken,
        [HTTP_HEADERS.contentType]: RPC_HTTP.documentMediaType,
        [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
        Accept: RPC_HTTP.documentMediaType,
        "content-length": Buffer.byteLength(body),
        expect: "100-continue",
      },
    });
    const awaitingBody = once(upload, "continue");
    const uploadClosed = once(upload, "close").catch((error: NodeJS.ErrnoException) => {
      if (error.code !== "ECONNRESET") throw error;
    });
    void uploadClosed.catch(() => {});
    upload.on("response", (response) => response.resume());
    try {
      await within(once(socket, "connect"), "a TCP connection with no request headers");
      upload.flushHeaders();
      await within(awaitingBody, "the Runtime starting to read the request body");
      await fixture.stopRuntimeProcess();
      await within(closed, "the unstarted HTTP connection closing");
      await within(uploadClosed, "the incomplete HTTP upload closing");
      const ending = within(events.next(), "the admitted subscription ending");
      await expect(ending).rejects.toBeInstanceOf(RpcStreamError);
      await expect(ending).rejects.toMatchObject({
        data: { code: "unavailable", recovery: "wait" },
        requestId: expect.any(String),
        reconnect: true,
      });
      await expect(ending).rejects.not.toHaveProperty("data.recorded");
    } finally {
      socket.destroy();
      upload.destroy();
    }
  }, 30_000);
});
