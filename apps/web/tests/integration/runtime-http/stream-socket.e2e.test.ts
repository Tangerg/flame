import {
  createFlameClient,
  createHttpTransport,
  createStreamSocket,
  RpcConnectionError,
  RpcStreamError,
} from "@flame/runtime-client";
import { HTTP_ENDPOINTS } from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { watchCatalog, within } from "./observation";

const connectionsPerBrowser = 6;
const sessions = { topics: [{ name: "sessions" as const }] };

describe("Go Runtime ↔ WebSocket ↔ TypeScript SDK: a window's streams", () => {
  const fixture = useRuntimeFixture("stream-socket", { packages: [] });

  it("refuses a page from an origin this Runtime does not serve", async () => {
    const url = fixture.baseUrl.replace(/^http/u, "ws") + HTTP_ENDPOINTS.streams.path;
    const open = (origin: string) => {
      // Node accepts request headers where browsers accept subprotocols.
      const socket = new WebSocket(url, { headers: { Origin: origin } } as unknown as string[]);
      const settled = Promise.withResolvers<string>();
      socket.addEventListener("open", () => settled.resolve("open"));
      socket.addEventListener("close", () => settled.resolve("closed"));
      return within(settled.promise, `the socket from ${origin}`).finally(() => socket.close());
    };
    await expect(open(fixture.baseUrl)).resolves.toBe("open");
    await expect(open("https://elsewhere.example")).resolves.toBe("closed");
  });

  it("keeps a late subscriber off a retired window socket", async () => {
    const streams = createStreamSocket(fixture.baseUrl);
    const panel = createFlameClient(
      createHttpTransport({ baseUrl: fixture.baseUrl, localToken: fixture.localToken, streams }),
      { capabilities: () => fixture.discovery },
    );
    try {
      streams.close();
      await expect(panel.runtime.watch(sessions)).rejects.toBeInstanceOf(RpcConnectionError);
    } finally {
      await panel.close();
      streams.close();
    }
  });

  it("carries more streams than a browser has connections and ends each on its own", async () => {
    const streams = createStreamSocket(fixture.baseUrl);
    // Separate clients keep the SDK from sharing one stream among equal topics.
    const connect = (localToken: string) =>
      createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken,
          expectedScope: fixture.discovery.scope,
          streams,
        }),
        { capabilities: () => fixture.discovery },
      );
    const newSession = () => fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const panels = Array.from({ length: 2 * connectionsPerBrowser }, () =>
      connect(fixture.localToken),
    );
    const stranger = connect("another-token");
    try {
      const [leaving, ...staying] = await Promise.all(
        panels.map((panel) => watchCatalog(panel, sessions)),
      );
      await expect(stranger.runtime.watch(sessions)).rejects.toMatchObject({ status: 401 });
      await newSession();
      await within(
        Promise.all([leaving!, ...staying].map(({ events }) => events.next())),
        "every panel's event",
      );

      await leaving!.close();
      await newSession();
      await within(Promise.all(staying.map(({ events }) => events.next())), "the next event");

      const endings = Promise.allSettled(
        staying.map(async ({ events }) => {
          while (!(await events.next()).done) {}
        }),
      );
      await fixture.stopRuntimeProcess();
      for (const ending of await within(endings, "the streams ending with the Runtime")) {
        expect(ending).toMatchObject({ reason: expect.any(RpcStreamError) });
      }
    } finally {
      await Promise.all([...panels, stranger].map((client) => client.close()));
      streams.close();
    }
  }, 30_000);
});
