import { once } from "node:events";
import { createServer } from "node:http";
import { join } from "node:path";
import { HTTP_HEADERS, type Session } from "@flame/runtime-client/wire";
import { describe, expect, it, onTestFinished } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { within } from "./observation";

describe("Go CLI ↔ HTTP Runtime: session fork settlement", () => {
  const fixture = useRuntimeFixture("cli-fork", { packages: ["providers"] });

  it("replays the original fork when the CLI exits before receiving the acknowledgement", async () => {
    const parent = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
    const title = "Original CLI fork";
    const committed = Promise.withResolvers<Session>();
    let captured = false;
    const proxy = createServer((request, response) => {
      void (async () => {
        let body = "";
        for await (const chunk of request.setEncoding("utf8")) body += chunk;
        const metadata: Record<string, string> = {};
        for (const name of [
          HTTP_HEADERS.method,
          HTTP_HEADERS.idempotencyKey,
          HTTP_HEADERS.idempotencyNamespace,
        ]) {
          const value = request.headers[name.toLowerCase()];
          if (typeof value === "string") metadata[name] = value;
        }
        const upstream = await fixture.postRPCDocument(body, metadata);
        const document = await upstream.text();
        if (!captured && metadata[HTTP_HEADERS.method] === "sessions.fork") {
          const { result } = JSON.parse(document) as { result?: Session };
          if (!result) throw new Error("the original fork did not commit: " + document);
          captured = true;
          committed.resolve(result);
          return;
        }
        response.writeHead(upstream.status, Object.fromEntries(upstream.headers));
        response.end(document);
      })().catch((cause: unknown) => {
        committed.reject(cause);
        response.destroy(cause instanceof Error ? cause : undefined);
      });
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
      parent.id,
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
    expect(sessions.data.map(({ id }) => id)).toEqual([child.id]);
  });
});
