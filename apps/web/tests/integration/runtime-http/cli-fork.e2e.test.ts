import { once } from "node:events";
import { createServer, request } from "node:http";
import { join } from "node:path";
import { HTTP_HEADERS, type Forked, type Session } from "@flame/runtime-client/wire";
import { describe, expect, it, onTestFinished } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { within } from "./observation";

describe("Go CLI ↔ HTTP Runtime: session fork settlement", () => {
  const fixture = useRuntimeFixture("cli-fork", { packages: ["providers"] });

  it("replays the original fork when the CLI exits before receiving the acknowledgement", async () => {
    const parent = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const title = "Original CLI fork";
    const committed = Promise.withResolvers<Session>();
    let captured = false;
    const proxy = createServer((incoming, response) => {
      const target = new URL(fixture.baseUrl);
      const forwarded = request(target, {
        path: incoming.url,
        method: incoming.method,
        headers: { ...incoming.headers, host: target.host },
      });
      forwarded.on("error", (error) => response.destroy(error));
      forwarded.on("response", (reply) => {
        if (captured || incoming.headers[HTTP_HEADERS.method.toLowerCase()] !== "history.fork") {
          response.writeHead(reply.statusCode!, reply.headers);
          reply.pipe(response);
          return;
        }
        captured = true;
        void (async () => {
          let document = "";
          for await (const chunk of reply.setEncoding("utf8")) {
            document += chunk;
          }
          const { result } = JSON.parse(document) as { result?: { value: Forked } };
          if (!result) throw new Error("the original fork did not commit: " + document);
          committed.resolve(result.value.session);
        })().catch(committed.reject);
      });
      incoming.pipe(forwarded);
    });
    proxy.listen(0, "127.0.0.1");
    await once(proxy, "listening");
    onTestFinished(() => {
      proxy.closeAllConnections();
      return new Promise<void>((resolve) => proxy.close(() => resolve()));
    });
    const address = proxy.address();
    if (!address || typeof address === "string") throw new Error("the proxy did not bind TCP");
    const args = [
      "--runtime-url",
      "http://127.0.0.1:" + address.port,
      "sessions",
      "fork",
      parent.card.session.id,
      "--title",
      title,
    ];
    const home = join(fixture.suiteRoot, "cli-fork-authoring");
    const first = fixture.startCLI(args, home);
    let child: Session;
    try {
      child = await within(
        Promise.race([
          committed.promise,
          first.done.then(({ stderr }) => {
            throw new Error("the first CLI exited: " + stderr);
          }),
        ]),
        "the committed fork before its acknowledgement",
      );
    } finally {
      first.child.kill("SIGKILL");
      await within(first.done, "the disconnected CLI");
    }
    const resumed = fixture.startCLI(args, home);
    try {
      await expect(within(resumed.done, "CLI fork recovery")).resolves.toMatchObject({
        code: 0,
        stdout: child.id + "\n",
      });
    } finally {
      if (resumed.child.exitCode === null) resumed.child.kill("SIGKILL");
      await within(resumed.done, "the recovered CLI exit");
    }
    const sessions = await fixture.client.sessions.list({ search: title });
    expect(sessions.items.map(({ session: { id } }) => id)).toEqual([child.id]);
  });
});
