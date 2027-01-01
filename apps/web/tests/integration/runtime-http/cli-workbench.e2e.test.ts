import { openingDraft, stageInput } from "@/features/agent/adapters/runtimeContent";
import { pixel, readArchive, restoreArchive, reviewRestore } from "./transfer";

import { once } from "node:events";
import { createServer, request } from "node:http";
import { join } from "node:path";
import { asSessionId, createFlameClient, createHttpTransport } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import {
  awaitRun,
  runKey,
  within,
  response,
  waitingSet,
  onlyApproval,
  sessionKey,
} from "./observation";

describe("CLI Workbench Runtime ownership", () => {
  const original = useRuntimeFixture({
    packages: ["providers", "plans"],
  });
  const replacement = useRuntimeFixture({
    packages: ["providers", "plans"],
  });

  it("restores a complete delegated history into an empty store without transferring charges or approval authority", async () => {
    const {
      card: { session },
    } = await original.client.sessions.create({
      workspaceId: original.workspaceId,
      title: "Move a completed Run",
    });
    const sessionId = asSessionId(session.id);
    const started = await original.client.runs.start({
      target: await original.startTarget(sessionId),
      input: await stageInput(original.client, [
        { kind: "text", text: "E2E_PLAN E2E_RICH_TRANSFER finish this Run" },
        { kind: "image", mime: pixel.mime, data: pixel.data },
      ]),
    });
    const requests = await waitingSet(original.client, started);
    const child = onlyApproval(requests);
    expect(child.runId).not.toBe(started.runId);
    const remember = child.options.remember.find(({ scope }) => scope === "session");
    if (!remember) throw new Error("missing session approval");
    const { preview } = await original.client.requests.preview({
      ...sessionKey(started),
      condition: requests.condition,
      requestId: child.id,
      decision: "allow",
      rememberId: remember.id,
    });
    await original.client.runs.respond(
      response(requests, { requestId: child.id, decision: "allow", preview }),
    );
    expect((await awaitRun(original.client, started)).outcome?.kind).toBe("completed");
    const key = runKey(started);
    const detail = await original.client.runs.get(key);
    expect(detail.localCallsUsed).toBeGreaterThan(0);
    const archive = await readArchive(original.client, sessionId);
    expect(archive.runs).toHaveLength(2);
    expect(archive.runs.map((item) => item.id)).toContain(child.runId);
    const calls = archive.items.filter((item) => item.kind === "tool");
    expect(calls.length).toBeGreaterThanOrEqual(3);
    for (const call of calls) {
      expect(call.invocation).toBeDefined();
    }
    expect(archive.plan?.steps).toHaveLength(2);
    expect(archive.blobs.length).toBeGreaterThan(0);
    expect(archive.runs.find((run) => run.id === started.runId)?.messages?.length).toBeGreaterThan(
      0,
    );
    expect(archive.runs.find((run) => run.id === child.runId)?.messages).toBeUndefined();
    expect((await replacement.client.sessions.list()).items).toEqual([]);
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
      run: { activeMs: detail.run.activeMs, usage: detail.run.usage },
    });
    expect(await charges()).toEqual(before);
    const client = replacement.client;
    expect(imported.session.id).toBe(sessionId);
    expect(imported.session.historyId).not.toBe(started.historyId);
    const restoredKey = { sessionId, historyId: imported.session.historyId };
    const again = await readArchive(client, sessionId);
    expect(again.runs).toEqual(archive.runs);
    expect(again.items.map(({ id }) => id)).toEqual(archive.items.map(({ id }) => id));
    expect(again.plan?.steps).toEqual(archive.plan?.steps);
    expect(again.items.filter((item) => item.kind === "tool")).toEqual(calls);
    const opening = await client.items.get({ ...restoredKey, itemId: started.userItemId });
    if (opening.body.type !== "message") throw new Error("missing restored image message");
    expect(await openingDraft(client, opening.body.blocks)).toContainEqual(
      expect.objectContaining({ kind: "image", data: pixel.data }),
    );
    expect((await client.rules.list({ sessionId })).items).toEqual([]);
    await expect(
      reviewRestore(client, replacement.workspaceId, archive, "create"),
    ).rejects.toMatchObject({ data: { code: "identity_conflict" } });
    expect((await client.sessions.get(sessionId)).card.session.historyId).toBe(
      restoredKey.historyId,
    );
    const copy = await client.history.fork(
      await client.history.preview({
        ...restoredKey,
        kind: "fork",
        destination: { workspaceId: replacement.workspaceId, title: "Separate copy" },
        boundary: { position: "through", runId: started.runId },
      }),
    );
    expect(copy.session.id).not.toBe(sessionId);
    const copied = await readArchive(client, copy.session.id);
    expect(copied.runs).toHaveLength(archive.runs.length);
    for (const item of copied.runs) {
      expect(archive.runs.map(({ id }) => id)).not.toContain(item.id);
    }
    expect(await charges()).toEqual(before);
    const continued = await client.runs.start({
      target: await replacement.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_TRANSFER_CONTINUE require local approval." }],
    });
    const fresh = await waitingSet(client, continued);
    const request = onlyApproval(fresh);
    expect(request.options.proposal.arguments).toEqual(child.options.proposal.arguments);
    await client.runs.respond(response(fresh, { requestId: request.id, decision: "allow" }));
    expect((await awaitRun(client, continued)).outcome?.kind).toBe("completed");
    expect((await client.runs.get(runKey(continued))).localCallsUsed).toBeGreaterThan(0);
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
      for await (const chunk of incoming.setEncoding("utf8")) {
        body += chunk;
      }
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

      const sessionId = asSessionId(parent.card.session.id);
      const originalWeb = createFlameClient(
        createHttpTransport({ baseUrl: endpoint, localToken: original.localToken }),
      );
      const originalCLI = startFork();
      const [description, view] = await Promise.all([
        originalWeb.runtime.describe(),
        originalWeb.sessions.snapshot({ sessionId }),
      ]);
      expect(description.scope).toBe(firstNamespace);
      const oldAction = view.info.current.start.condition;
      if (!oldAction) throw new Error("missing original action");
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
        await originalWeb.close();
      }
      const originalKey = forkRequests[0]?.key;
      expect(originalKey).toEqual(expect.any(String));
      expect(forkRequests.every(({ key }) => key === originalKey)).toBe(true);
      const originalAttempts = forkRequests.length;

      target = replacement.baseUrl;
      refuseFork = false;
      const replacementWeb = createFlameClient(
        createHttpTransport({ baseUrl: endpoint, localToken: replacement.localToken }),
        { capabilities: () => replacement.discovery },
      );
      try {
        expect((await replacementWeb.runtime.describe()).scope).toBe(secondNamespace);
        const stale = await replacement.postRPC(
          "commands.get",
          { key: originalKey },
          { [HTTP_HEADERS.scope]: firstNamespace },
        );
        expect(stale.status).toBe(409);
        await expect(stale.json()).resolves.toMatchObject({
          failure: { code: "scope_mismatch", recorded: false },
        });
        await expect(
          replacementWeb.commands.get({ key: String(originalKey) }),
        ).resolves.toMatchObject({ state: "absent" });
        await expect(
          replacementWeb.runs.start({
            target: { ...(await replacement.startTarget(sessionId)), condition: oldAction },
            input: [{ kind: "text", text: "Never delivered to a different store" }],
          }),
        ).rejects.toMatchObject({ data: { code: "condition_stale" } });
        expect((await replacementWeb.runs.list({ sessionId })).items).toEqual([]);
      } finally {
        await replacementWeb.close();
      }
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
      expect((await original.client.runtime.describe()).scope).toBe(firstNamespace);
      const sameStore = await fork("the CLI fork against the original store again", endpoint + "/");
      expect(sameStore, sameStore.stderr).toMatchObject({ code: 0 });
      const originalID = sameStore.stdout.trim();
      expect(originalID).not.toBe(newID);
      const forks = await original.client.sessions.list({ search: "Fork at address" });
      expect(forks.items.map(({ session }) => session.id)).toEqual([originalID]);
      // Only the store that the first fork was sent to brings it to its end.
      const command = { key: String(originalKey) };
      await expect(original.client.commands.get(command)).resolves.toMatchObject({
        state: "retired",
        retirement: { prior: "absent" },
      });
      await expect(replacement.client.commands.get(command)).resolves.toMatchObject({
        state: "absent",
      });
    } finally {
      await new Promise<void>((resolve, reject) =>
        proxy.close((error) => (error ? reject(error) : resolve())),
      );
    }
  }, 30_000);
});
