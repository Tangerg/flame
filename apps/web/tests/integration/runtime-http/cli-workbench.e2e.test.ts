import { readArchive, restoreArchive } from "./transfer";

import { once } from "node:events";
import { createServer, request } from "node:http";
import { join } from "node:path";
import { asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { awaitRun, runKey, within } from "./observation";

describe("CLI Workbench Runtime ownership", () => {
  const original = useRuntimeFixture("cli-workbench-original", { packages: ["providers"] });
  const replacement = useRuntimeFixture("cli-workbench-replacement", { packages: ["providers"] });

  it("carries historical steps and usage without charging provider attempts to the receiving store", async () => {
    const {
      card: { session },
    } = await original.client.sessions.create({
      workspaceId: original.workspaceId,
      title: "Move a completed Run",
    });
    const sessionId = asSessionId(session.id);
    const started = await original.client.runs.start({
      target: await original.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_RUN finish this Run" }],
    });
    expect((await awaitRun(original.client, started)).outcome?.kind).toBe("completed");
    const key = runKey(started);
    const detail = await original.client.runs.get(key);
    expect(detail.localCallsUsed).toBeGreaterThan(0);
    const archive = await readArchive(original.client, sessionId);
    const charges = async () =>
      (await replacement.client.usage.report({ groupBy: ["session"] })).totals;
    const before = await charges();
    const imported = await restoreArchive(
      replacement.client,
      replacement.workspaceId,
      archive,
      "create",
    );
    const restored = await replacement.client.runs.get({
      ...key,
      historyId: imported.session.historyId,
    });
    expect(restored).toMatchObject({
      localCallsUsed: 0,
      steps: detail.steps,
      activeMs: detail.activeMs,
      usage: detail.usage,
    });
    expect(await charges()).toEqual(before);
  }, 30_000);

  it("keeps an unconfirmed fork with its original Runtime store", async () => {
    const firstNamespace = original.discovery?.scope;
    const secondNamespace = replacement.discovery?.scope;
    expect(firstNamespace).toBeTruthy();
    expect(secondNamespace).toBeTruthy();
    expect(secondNamespace).not.toBe(firstNamespace);
    const parent = await original.client.sessions.create({ title: "Original fork source" });
    const artifact = await readArchive(original.client, asSessionId(parent.card.session.id));
    if (!artifact) throw new Error("Runtime omitted the original Session artifact");
    const imported = await restoreArchive(
      replacement.client,
      replacement.workspaceId,
      artifact,
      "create",
    );
    expect(imported.session.id).toBe(parent.card.session.id);

    let target = original.baseUrl;
    let refuseFork = true;
    const originalDispatch = Promise.withResolvers<void>();
    const forkRequests: { target: string; key: string | string[] | undefined }[] = [];
    const proxy = createServer(async (incoming, response) => {
      let body = "";
      for await (const chunk of incoming.setEncoding("utf8")) body += chunk;
      if (incoming.headers[HTTP_HEADERS.method.toLowerCase()] === "history.fork") {
        forkRequests.push({
          target,
          key: rpcCommandKey(body) ?? undefined,
        });
        if (refuseFork) {
          response.writeHead(503).end();
          originalDispatch.resolve();
          return;
        }
      }
      const upstream = new URL(incoming.url ?? "/", target);
      const forwarded = request(
        upstream,
        { method: incoming.method, headers: { ...incoming.headers, host: upstream.host } },
        (reply) => {
          response.writeHead(reply.statusCode!, reply.headers);
          reply.pipe(response);
        },
      );
      forwarded.on("error", (error) => response.destroy(error));
      forwarded.end(body);
    });
    const listening = once(proxy, "listening");
    proxy.listen(0, "127.0.0.1");
    await listening;
    try {
      const address = proxy.address();
      if (!address || typeof address === "string") throw new Error("CLI relay did not bind TCP");
      const endpoint = `http://127.0.0.1:${address.port}`;
      const home = join(original.suiteRoot, "cli-workbench-replacement-test");
      const startFork = (runtimeURL = endpoint) =>
        (target === original.baseUrl ? original : replacement).startCLI(
          [
            "--runtime-url",
            runtimeURL,
            "sessions",
            "fork",
            parent.card.session.id,
            "--title",
            "Fork at address",
          ],
          home,
        );
      const fork = async (phase: string, runtimeURL?: string) => {
        const command = startFork(runtimeURL);
        try {
          return await within(command.done, phase);
        } finally {
          if (command.child.exitCode === null) command.child.kill("SIGKILL");
          await command.done;
        }
      };

      const originalCLI = startFork();
      try {
        await within(
          Promise.race([
            originalDispatch.promise,
            originalCLI.done.then(({ stderr }) => {
              throw new Error(`CLI exited before attempting its original fork: ${stderr}`);
            }),
          ]),
          "the original CLI fork request",
        );
      } finally {
        if (originalCLI.child.exitCode === null) originalCLI.child.kill("SIGKILL");
        await originalCLI.done;
      }
      const originalKey = forkRequests[0]?.key;
      expect(originalKey).toEqual(expect.any(String));
      expect(forkRequests.every(({ key }) => key === originalKey)).toBe(true);
      const originalAttempts = forkRequests.length;

      target = replacement.baseUrl;
      refuseFork = false;
      const newStore = await fork("the CLI fork against the replacement store");
      expect(newStore, newStore.stderr).toMatchObject({ code: 0 });
      const newKey = forkRequests[originalAttempts]?.key;
      expect(newKey).toEqual(expect.any(String));
      expect(newKey).not.toBe(originalKey);
      const newID = newStore.stdout.trim();
      await expect(replacement.client.sessions.get(asSessionId(newID))).resolves.toMatchObject({
        card: {
          session: {
            title: "Fork at address",
          },
        },
      });

      target = original.baseUrl;
      const sameStore = await fork(
        "the original CLI fork to resume after reattachment",
        endpoint + "/",
      );
      expect(sameStore, sameStore.stderr).toMatchObject({ code: 0 });
      expect(forkRequests.at(-1)).toEqual({ target, key: originalKey });
      const originalID = sameStore.stdout.trim();
      expect(originalID).not.toBe(newID);
      await expect(original.client.sessions.get(asSessionId(originalID))).resolves.toMatchObject({
        card: {
          session: {
            title: "Fork at address",
          },
        },
      });
    } finally {
      await new Promise<void>((resolve, reject) =>
        proxy.close((error) => (error ? reject(error) : resolve())),
      );
    }
  }, 30_000);
});
