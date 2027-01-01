import { readArchive, readMarkdown, reviewRestore, restoreArchive } from "./transfer";

import { parseJSON, stringifyJSON, type JSONValue } from "@frame/sdk/json";
import { describe, expect, it, onTestFinished } from "vitest";
import { releaseID } from "@/features/plugins/application/packages";
import { createShells } from "@/features/shells/adapters/runtimeShells";
import { ShellLog } from "@/features/shells/application/shellLog";
import { openComponentRealm } from "./componentRealm";
import {
  applySessionChange,
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  RpcProtocolError,
  RpcStreamError,
} from "@flame/runtime-client";
import { wireMethodRequiresIdempotency, type WireMethodName } from "@flame/runtime-client/methods";
import {
  HTTP_HEADERS,
  PROTOCOL_VERSION,
  RPC_HTTP,
  type ItemPage,
  type SessionView,
} from "@flame/runtime-client/wire";
import { createProviderGate } from "./fakeProvider";
import {
  collectSessionChanges,
  currentPlan,
  nextInvalidation,
  nextSingleSessionChange,
  watchCatalog,
  within,
  waitingSet,
  response,
  sessionKey,
  runKey,
  awaitRun,
  modelCalls,
} from "./observation";
import { useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";

function patchSSEEnvelope(frame: string, fields: Record<string, JSONValue>): string {
  return frame.replace(/^data: (.+)$/m, (_, encoded) => {
    const notification = parseJSON(encoded) as Record<string, JSONValue>;
    return `data: ${stringifyJSON({ ...notification, ...fields })}`;
  });
}

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: runs", () => {
  const fixture = useRuntimeFixture({
    packages: ["feedback", "plans", "providers", "trajectory", "tool-results"],
  });

  async function launchShell(text: string, edits?: { command: string; description: string }) {
    const { client } = fixture;
    const session = await client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const started = await client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text }],
    });
    const set = await waitingSet(client, started);
    const approval = set.requests[0];
    if (approval?.kind !== "approval") throw new Error("expected a shell approval");
    const { events } = await watchCatalog(client, { topics: [{ name: "shells" }] });
    const answer = { requestId: approval.id, decision: "allow" as const };
    if (edits) {
      const { preview } = await client.requests.preview({
        ...sessionKey(set),
        condition: set.condition,
        ...answer,
        arguments: edits,
      });
      await client.runs.respond(response(set, { ...answer, preview }));
    } else {
      await client.runs.respond(response(set, answer));
    }
    await awaitRun(client, started);
    return { sessionId, started, events };
  }

  function outputReader(shell: { id: string; sessionId: string }) {
    const shells = createShells(() => fixture.client);
    const log = new ShellLog();
    return {
      log,
      text: () => log.view().lines.map(({ text }) => text),
      follow: (signal: AbortSignal) =>
        log.follow((from) => shells.follow(shell, from, signal), signal),
      stop: () => shells.stop(shell),
    };
  }

  it("drains every retained byte even when the first page already reports exit", async () => {
    // Split the first UTF-8 character across the 256 KiB page boundary.
    const { sessionId, started, events } = await launchShell("E2E_APPROVAL print the build log.", {
      command: "printf '%0262143d中文' 0",
      description: "Print the build log",
    });
    await nextSingleSessionChange(events, "shells", sessionId);
    const { shells } = fixture.client;
    const [shell] = (await shells.list({ sessionId, runId: started.runId, state: "exited" })).items;
    if (!shell || shell.exitCode !== 0) throw new Error("missing completed command log");
    const ref = { sessionId, shellId: shell.id };
    const log = await shells.watch(ref);
    expect(log.result).toMatchObject({ shell, from: "0" });
    const chunks: Buffer[] = [];
    let exited = false;
    for await (const frame of log.events) {
      if (frame.exit) {
        expect(frame.exit).toMatchObject({
          shellId: shell.id,
          state: "exited",
          exitCode: 0,
          next: shell.next,
        });
        exited = true;
        continue;
      }
      expect(exited).toBe(false);
      expect(frame.data.offset).toBe(String(Buffer.concat(chunks).length));
      chunks.push(Buffer.from(frame.data.bytes, "base64"));
    }
    expect(exited).toBe(true);
    expect(chunks).toHaveLength(2);
    expect(Buffer.concat(chunks).toString()).toBe("0".repeat(262143) + "中文");
    const whole = outputReader(shell);
    await whole.follow(AbortSignal.timeout(10_000));
    expect(whole.log.view().state).toBe("ended");
    expect(whole.text()).toEqual(["0".repeat(262143) + "中文"]);
    await expect(shells.watch({ ...ref, offset: "9007199254740993" })).rejects.toMatchObject({
      data: { code: "offset_invalid" },
    });
    const release = shells.release({ ...ref, version: shell.version });
    const removed = await release;
    expect(removed.id).toBe(shell.id);
    await expect(release.retry()).resolves.toEqual(removed);
    await nextSingleSessionChange(events, "shells", sessionId);
    expect((await shells.list({ sessionId })).items).toEqual([]);
    await expect(shells.watch(ref)).rejects.toMatchObject({ data: { code: "output_released" } });
    const late = outputReader(shell);
    await late.follow(AbortSignal.timeout(10_000));
    expect(late.log.view()).toEqual({ lines: [], state: "released" });
  }, 30_000);

  it("reads a background command on from where a lost connection left it, until it is stopped", async () => {
    const { sessionId, events } = await launchShell("E2E_BACKGROUND_SHELL");
    await nextSingleSessionChange(events, "shells", sessionId);
    const [shell] = (await fixture.client.shells.list({ sessionId, state: "running" })).items;
    if (!shell) throw new Error("missing live shell");
    const { log, text, follow, stop } = outputReader(shell);
    const connection = new AbortController();
    const lost = follow(connection.signal);
    const read = Promise.withResolvers<void>();
    log.subscribe(() => {
      if (text()[0] === "中文") read.resolve();
    });
    await within(read.promise, "the output that the command has written");
    connection.abort();
    await within(lost, "the reading to stop with its connection");
    const ended = follow(new AbortController().signal);
    await stop();
    await within(ended, "the end of the output");
    expect(log.view().state).toBe("ended");
    expect(text()).toEqual(["中文"]);
  }, 30_000);

  it("projects only the captured result and refuses to retarget its reads", async () => {
    const installed = await fixture.packageNamed("flame.tool-results");
    const entry = installed.release.components.find((value) => value.id === "read-tool-result")!;
    const { started } = await launchShell("E2E_APPROVAL print a short tool result.");
    const items = await fixture.client.items.list(runKey(started)).autoPagingToArray();
    const result = items.find((item) => item.kind === "tool" && !!item.finishedAt);
    const message = items.find((item) => item.kind === "user");
    if (!result || !message) throw new Error("Expected a message and finished tool result");
    const key = { ...sessionKey(started), itemId: result.id };
    const reader = await openComponentRealm(
      fixture,
      { ...releaseID(installed), componentId: entry.id, path: entry.entry },
      { scope: "toolResult", ...key },
    );
    try {
      const { access } = reader;
      if (access.scope !== "toolResult") throw new Error("Unexpected capture");
      expect(Object.keys(access.runtime).sort()).toEqual(["content", "items", "runtime"]);
      expect(Object.keys(access.runtime.items).sort()).toEqual(["get", "result"]);
      expect(Object.keys(access.runtime.content)).toEqual(["read"]);
      expect((await access.runtime.items.get(key)).id).toBe(result.id);
      await expect(access.runtime.items.get({ ...key, itemId: message.id })).rejects.toMatchObject({
        data: { code: "audience_forbidden" },
      });
      await expect(reader.client.items.list(sessionKey(started))).rejects.toMatchObject({
        data: { code: "audience_forbidden" },
      });
    } finally {
      await reader.close();
    }
  }, 30_000);

  it("revokes idle session and shell streams when the granting host releases its use", async () => {
    const installed = await fixture.packageNamed("flame.trajectory");
    const component = installed.release.components.find((entry) => entry.id === "trajectory")!;
    const asset = { ...releaseID(installed), componentId: component.id, path: component.entry };
    const { sessionId, started, events } = await launchShell("E2E_BACKGROUND_SHELL");
    await nextSingleSessionChange(events, "shells", sessionId);
    const { shells } = fixture.client;
    const query = { sessionId, runId: started.runId, state: "running" as const };
    const [shell] = (await shells.list(query)).items;
    if (!shell) throw new Error("missing live shell");
    const ref = { sessionId, shellId: shell.id };
    const bytes = Buffer.from("中文");
    const owner = (await shells.watch(ref)).events[Symbol.asyncIterator]();
    const interrupted = (await shells.watch(ref)).events[Symbol.asyncIterator]();
    const decoder = new TextDecoder("utf-8", { fatal: true });
    try {
      const first = await within(interrupted.next(), "the second observer reading the first byte");
      if (first.done || !first.value.data) throw new Error("no first shell chunk");
      const prefix = Buffer.from(first.value.data.bytes, "base64").subarray(0, 1);
      expect(decoder.decode(prefix, { stream: true })).toBe("");
      await interrupted.return?.();
      let received = 0;
      while (received < bytes.length) {
        const page = await within(owner.next(), "the owner's shell output");
        if (page.done || !page.value.data) throw new Error("shell ended before its marker");
        const { offset, next, bytes: chunk } = page.value.data;
        expect(offset).toBe(String(received));
        expect(Buffer.from(chunk, "base64")).toEqual(bytes.subarray(received, Number(next)));
        received = Number(next);
      }
      const live = await openComponentRealm(fixture, asset, {
        scope: "session",
        ...sessionKey(started),
      });
      expect(live.access.runtime).not.toHaveProperty("sessions.create");
      expect(live.access.runtime).not.toHaveProperty("tasks");
      expect(live.access.runtime).not.toHaveProperty("content.stage");
      expect(live.access.runtime).toHaveProperty("shells.watch");
      // Keep transport cancellation separate from retirement of the Use.
      const observe = async () => {
        try {
          const observer = await fixture.openBrowserClient(
            { credential: live.credential, use: live.use },
            asset,
          );
          onTestFinished(() => observer.close());
          const session = await observer.sessions.watch({ sessionId, previews: false });
          const log = await observer.shells.watch({ ...ref, offset: "1" });
          const pages = log.events[Symbol.asyncIterator]();
          expect(await within(pages.next(), "the independent shell tail")).toMatchObject({
            value: {
              data: {
                shellId: shell.id,
                offset: "1",
                bytes: bytes.subarray(1).toString("base64"),
                hasMore: false,
              },
            },
          });
          return [session.events[Symbol.asyncIterator](), pages] as const;
        } finally {
          await live.close();
        }
      };
      for (const stream of await observe()) {
        const end: Promise<unknown> = stream.next();
        const failure = await within(
          end.catch((error: unknown) => error),
          "revocation of the idle observation",
        );
        expect(failure).toBeInstanceOf(RpcStreamError);
        expect(failure).toMatchObject({ data: { code: "forbidden" }, reconnect: false });
      }
      expect((await shells.list(query)).items).toContainEqual(
        expect.objectContaining({ id: shell.id }),
      );
    } finally {
      const stop = shells.stop(ref);
      const stopped = await stop;
      await expect(
        fixture.client.commands.get({ key: stop.idempotencyKey }),
      ).resolves.toMatchObject({
        state: "accepted",
        outcome: "done",
        decision: { value: stopped },
      });
    }
    expect(
      await within(owner.next(), "the owner's shell exit after component revocation"),
    ).toMatchObject({
      value: { exit: { shellId: shell.id, state: "exited", next: String(bytes.length) } },
    });
    expect((await within(owner.next(), "the end of the shell stream")).done).toBe(true);
    const from = { ...ref, offset: "1" };
    const opening = shells.watch(from);
    from.offset = "0";
    const tail = await opening;
    const replay = await Array.fromAsync(tail.events);
    expect(replay).toMatchObject([
      { data: { offset: "1", bytes: bytes.subarray(1).toString("base64") } },
      { exit: { state: "exited", next: String(bytes.length) } },
    ]);
    expect(decoder.decode(Buffer.from(replay[0]!.data!.bytes, "base64"))).toBe("中文");
    await shells.release({ ...ref, version: tail.result.shell.version });
    await expect(shells.watch(ref)).rejects.toMatchObject({ data: { code: "output_released" } });
    await expect(shells.watch({ ...ref, offset: "1" })).rejects.toMatchObject({
      data: { code: "output_released" },
    });
  }, 30_000);

  it("returns the original acceptance without opening another observation", async () => {
    // A detached title request can change the session version between the
    // deletion read and its commit even after the opening Run has finished.
    const session = await fixture.client.sessions.create({ title: "Run acceptance replay" });
    const sessionId = asSessionId(session.card.session.id);
    const gate = createProviderGate("E2E_REPLAY_RECEIPT");
    fixture.providerGate = gate;
    let original: Response | undefined;
    let replayMediaType: string | null = null;
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.start") {
        return fetch(input, init);
      }
      original = await fetch(input, { ...init, signal: null });
      await within(gate.arrived.promise, "the original Run to reach the provider");
      const replay = await fetch(input, init);
      replayMediaType = replay.headers.get(HTTP_HEADERS.contentType);
      return replay;
    });
    try {
      const start = client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "E2E_REPLAY_RECEIPT retain this original acceptance." }],
      });
      const replay = await start;
      expect(replayMediaType).toContain(RPC_HTTP.documentMediaType);
      expect(replay.sessionId).toBe(sessionId);
      if (!original) throw new Error("the original Start response was not captured");
      expect(original.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.documentMediaType);
      gate.release.resolve();
      const opening = await original.json();
      const evidence = await fixture.client.commands.get({ key: start.idempotencyKey });
      expect(evidence).toMatchObject({
        state: "accepted",
        outcome: "done",
        receipt: {
          key: start.idempotencyKey,
          scope: fixture.discovery.scope,
          method: "runs.start",
          requestId: original.headers.get(HTTP_HEADERS.requestId),
        },
      });
      expect(opening).toMatchObject({
        result: { state: "done", receipt: evidence.receipt, value: replay },
      });
      expect(evidence.decision?.value).toEqual(replay);
      await awaitRun(fixture.client, replay);
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    } finally {
      gate.release.resolve();
      if (original && !original.bodyUsed) await original.body?.cancel();
      await client.close();
      fixture.providerGate = undefined;
    }
  });

  it("admits one concurrent opening and refuses a stale retry after its root finishes", async () => {
    const { client } = fixture;
    const session = await client.sessions.create();
    const sessionId = asSessionId(session.card.session.id);
    const target = await fixture.startTarget(sessionId);
    const gate = createProviderGate("E2E_OVERLAPPING_START");
    fixture.providerGate = gate;
    try {
      const submit = () =>
        client.runs.start({ target, input: [{ kind: "text", text: gate.marker }] });
      const first = submit(),
        second = submit();
      const results = await Promise.allSettled([first, second]);
      const win = results.findIndex((result) => result.status === "fulfilled");
      const winner = results[win],
        loser = results[1 - win];
      if (winner?.status !== "fulfilled" || loser?.status !== "rejected") {
        throw new Error("expected exactly one admission");
      }
      await within(gate.arrived.promise, "the winning model call");
      expect(loser.reason).toMatchObject({ data: { code: "session_busy" } });
      const accepted = win === 0 ? first : second,
        refused = win === 0 ? second : first;
      await expect(accepted.retry()).resolves.toEqual(winner.value);
      gate.release.resolve();
      await awaitRun(client, winner.value);
      await expect(refused.retry()).rejects.toMatchObject({ data: { code: "session_busy" } });
      await expect(submit()).rejects.toMatchObject({ data: { code: "condition_stale" } });
      expect((await client.runs.list({ sessionId })).items.map((run) => run.id)).toEqual([
        winner.value.runId,
      ]);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  });

  it("rejects items from another history before exposing a snapshot or page", async () => {
    const { client } = fixture;
    const { card } = await client.sessions.create({ workspaceId: fixture.workspaceId });
    const started = await client.runs.start({
      target: await fixture.startTarget(asSessionId(card.session.id)),
      input: [{ kind: "text", text: "E2E_RUN complete without tools." }],
    });
    await awaitRun(client, started);
    const reader = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method !== "sessions.snapshot" && method !== "items.list") return response;
      const body = (await response.json()) as { result: SessionView | ItemPage };
      const page = "info" in body.result ? body.result.items : body.result;
      const item = page.items[0]!;
      expect(item.historyId).toBe(started.historyId);
      item.historyId = "history_different";
      return Response.json(body, { headers: response.headers });
    });
    try {
      await expect(
        reader.sessions.snapshot({ sessionId: started.sessionId }),
      ).rejects.toBeInstanceOf(RpcProtocolError);
      await expect(reader.items.list(sessionKey(started))).rejects.toBeInstanceOf(RpcProtocolError);
    } finally {
      await reader.close();
    }
  });

  it("streams a complete run and reconciles its durable state", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP run lifecycle",
    });
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_RUN complete without tools." }],
    });
    const runId = asRunId(started.runId);
    await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
      status: "finished",
      outcome: { kind: "completed" },
    });
    const finished = await fixture.client.runs
      .get({
        sessionId: session.card.session.id,
        historyId: session.card.session.historyId,
        runId: runId,
      })
      .then(({ run }) => run);
    expect(finished).toMatchObject({
      id: runId,
      sessionId: session.card.session.id,
      status: "finished",
      outcome: { kind: "completed" },
    });
    const summary = await fixture.client.sessions.get(asSessionId(session.card.session.id));
    expect(summary.card.session.lastActivityAt).toBe(finished.finishedAt);
    expect(summary.card.session.updatedAt).toBe(session.card.session.updatedAt);
    expect(summary.card.session.version).toBe(session.card.session.version);
    await expect(fixture.client.items.list(sessionKey(started))).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({ kind: "user", runId: started.runId }),
        expect.objectContaining({ kind: "assistant", runId: started.runId }),
      ]),
    });
    await expect(
      fixture.client.usage.report({
        sessionId: asSessionId(session.card.session.id),
        groupBy: ["provider", "model"],
      }),
    ).resolves.toMatchObject({
      totals: { calls: 1, completed: 1, reported: 1, tokens: { input: "8", output: "4" } },
      items: [
        expect.objectContaining({
          provider: "openai-compatible",
          model: "e2e-model",
          tokens: expect.objectContaining({ input: "8", output: "4" }),
        }),
      ],
    });
  }, 30_000);

  it("shows what a lost watch missed to the watch that replaces it", async () => {
    const { client } = fixture;
    const session = await client.sessions.create();
    const sessionId = asSessionId(session.card.session.id);
    const gate = createProviderGate("E2E_SUBSCRIBE");
    fixture.providerGate = gate;
    try {
      const started = await client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the in-flight model call");
      const lost = await client.sessions.watch({ sessionId });
      expect(lost.result.info.card.activeRootId).toBe(started.runId);
      await lost.events[Symbol.asyncIterator]().return?.();
      gate.release.resolve();
      const completed = await awaitRun(client, started);
      const request = { sessionId: session.card.session.id };
      const replacement = client.sessions.watch(request);
      request.sessionId = "released";
      const { result, events } = await replacement;
      await events[Symbol.asyncIterator]().return?.();
      expect(result.items.runs).toEqual([completed]);
      expect(result.items.items.map(({ kind }) => kind)).toEqual(["assistant", "user"]);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  });

  it.each([
    {
      fault: "a different event name",
      path: "$.event",
      change: (frame: string) => frame.replace(/^event: rpc$/m, "event: diagnostic"),
    },
    {
      fault: "empty event data",
      path: "$",
      change: (frame: string) => frame.replace(/^data: .+$/m, "data:"),
    },
    {
      fault: "an undeclared JSON-RPC field",
      path: "$",
      change: (frame: string) => patchSSEEnvelope(frame, { undeclared: true }),
    },
    {
      fault: "no event",
      path: "sessions.watch.event.params",
      change: (frame: string) => patchSSEEnvelope(frame, { params: {} }),
    },
    {
      fault: "a change and a reset together",
      path: "sessions.watch.event.params",
      change: (frame: string) =>
        frame.replace('"change":', '"reset":{"reason":"deleted"},"change":'),
    },
    {
      fault: "an unknown notification method",
      path: "$.method",
      change: (frame: string) => patchSSEEnvelope(frame, { method: "notifications.unrecognized" }),
    },
  ] as const)(
    "rejects a Session change with $fault",
    async ({ change, path }) => {
      const { sessions } = fixture.client;
      const { id: sessionId, version } = (await sessions.create({ title: "Invalid stream" })).card
        .session;
      const client = fixture.createRuntimeClient(async (input, init) => {
        const source = await fetch(input, init);
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "sessions.watch") return source;
        if (!source.body) throw new Error("missing stream");
        await sessions.update({ sessionId, version, title: "Changed while watched" });
        const reader = source.body.pipeThrough(new TextDecoderStream()).getReader();
        let buffer = "";
        try {
          while (buffer.split("\n\n").length < 3) {
            const next = await reader.read();
            if (next.done) throw new Error("missing change");
            buffer += next.value;
          }
        } finally {
          await reader.cancel();
        }
        const [opening, frame] = buffer.split("\n\n");
        return new Response([opening, frame, change(frame!), ""].join("\n\n"), {
          headers: source.headers,
        });
      });
      try {
        const watch = await client.sessions.watch({ sessionId });
        const events = watch.events[Symbol.asyncIterator]();
        expect(await within(events.next(), "the first change")).toMatchObject({
          value: { change: { info: { card: { session: { title: "Changed while watched" } } } } },
        });
        await expect(within(events.next(), "the invalid change")).rejects.toSatisfy(
          (error: unknown) =>
            error instanceof RpcProtocolError &&
            error.violations[0]?.path === path &&
            Boolean(error.requestId),
        );
      } finally {
        await client.close();
      }
    },
    30_000,
  );

  it("streams a reply by UTF-8 offset and ends its preview after the message is committed", async () => {
    const session = await fixture.client.sessions.create({
      title: "Preview observation",
      workspaceId: fixture.workspaceId,
    });
    const sessionId = asSessionId(session.card.session.id);
    const signal = AbortSignal.timeout(15_000);
    const observed = await fixture.client.sessions.watch({ sessionId }, signal);
    const chunks = [...Array.from({ length: 512 }, () => "火🔥"), " done"];
    const gate = createProviderGate("E2E_UTF8_PREVIEW", { textChunks: chunks });
    fixture.providerGate = gate;
    const read = async () => {
      const encoder = new TextEncoder();
      let text = "";
      let item: string | undefined;
      let settled = false;
      let published = false;
      for await (const { change, preview, previewEnd } of observed.events) {
        if (preview) {
          item ??= preview.itemId;
          expect(preview.itemId).toBe(item);
          expect(preview.offset).toBe(String(encoder.encode(text).length));
          text += preview.text;
        }
        if (previewEnd && previewEnd.itemId === item) {
          expect(previewEnd.reason).toBe("settled");
          expect(published).toBe(true);
          settled = true;
        }
        if (change) {
          published ||= !!change.items?.some(
            (entry) => entry.kind === "assistant" && entry.state === "settled",
          );
        }
        if (published && settled) return text;
      }
      throw new Error("watch ended before the committed message and preview boundary");
    };
    try {
      const opening = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "E2E_UTF8_PREVIEW write a short greeting" }],
      });
      await within(gate.arrived.promise, "the first preview boundary");
      gate.release.resolve();
      const [text] = await Promise.all([read(), awaitRun(fixture.client, opening)]);
      expect(text).toBe(chunks.join(""));
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("delivers the committed answer to a slow preview consumer", async () => {
    const { client } = fixture;
    const session = await client.sessions.create();
    const sessionId = asSessionId(session.card.session.id);
    const textChunks = Array.from({ length: 2048 }, () => "x");
    const gate = createProviderGate("E2E_BUFFERED_PREVIEWS", { textChunks });
    fixture.providerGate = gate;
    const watch = await client.sessions.watch({ sessionId }, AbortSignal.timeout(20_000));
    const iterator = watch.events[Symbol.asyncIterator]();
    try {
      const started = await client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "streaming provider");
      gate.release.resolve();
      await awaitRun(client, started);
      let view = watch.result;
      for (;;) {
        const next = await iterator.next();
        if (next.done || next.value.reset) throw new Error("watch lost the committed view");
        const change = next.value.change;
        if (!change) continue;
        view = applySessionChange(view, change);
        if (view.info.card.lastRoot?.id === started.runId) {
          expect(view.items.items.find((item) => item.kind === "assistant")?.body).toMatchObject({
            type: "message",
            blocks: [{ kind: "text", text: textChunks.join("") }],
          });
          break;
        }
      }
    } finally {
      await iterator.return?.();
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("recovers the original Steer and keeps a second identical instruction distinct", async () => {
    const gate = createProviderGate("E2E_SHARED_STEER");
    fixture.providerGate = gate;
    const dispatchOpened = Promise.withResolvers<void>();
    const allowDispatch = Promise.withResolvers<void>();
    const mutationStorage = new MemoryMutationStorage();
    const openClient = (fetch?: typeof globalThis.fetch) =>
      createFlameClient(
        createHttpTransport({ baseUrl: fixture.baseUrl, localToken: fixture.localToken, fetch }),
        {
          capabilities: () => fixture.discovery,
          mutationStorage,
        },
      );
    const original = openClient(async (input, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "runs.steer") {
        dispatchOpened.resolve();
        await allowDispatch.promise;
      }
      return fetch(input, init);
    });
    let receiptAvailable = true;
    const recovering = openClient((input, init) => {
      if (
        !receiptAvailable &&
        new Headers(init?.headers).get(HTTP_HEADERS.method) === "commands.get"
      ) {
        return Promise.resolve(new Response(null, { status: 503 }));
      }
      return fetch(input, init);
    });
    try {
      const session = await fixture.client.sessions.create({ title: "Shared Steer recovery" });
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(asSessionId(session.card.session.id)),
        input: [{ kind: "text", text: "E2E_SHARED_STEER hold the model boundary." }],
      });
      await within(gate.arrived.promise, "the held model request");
      const runId = asRunId(started.runId);
      const steerText = "Apply the recovered instruction once.";
      const first = original.runs.steer({
        ...(await fixture.steerTarget(session.card.session, runId)),
        input: [{ kind: "text", text: steerText }],
      });
      const originalResult = first.then(
        (value) => ({ value }),
        (error: unknown) => ({ error }),
      );
      await within(dispatchOpened.promise, "the original Steer dispatch");
      const pending = (await recovering.runs.recoverCommands()).find(
        (command) => command.idempotencyKey === first.idempotencyKey,
      );
      if (pending?.operation !== "steer") throw new Error("expected the original Steer");
      expect(pending.observation.type).toBe("notRecorded");

      const retry = pending.retry();
      expect(retry.idempotencyKey).toBe(first.idempotencyKey);
      const accepted = await retry;
      expect(accepted.disposition).toBe("pending");
      expect(mutationStorage.size).toBe(0);

      allowDispatch.resolve();
      expect(await originalResult).toEqual({ value: accepted });
      expect(mutationStorage.size).toBe(0);

      receiptAvailable = false;
      const stale = pending.retry();
      await expect(stale).rejects.toMatchObject({ name: "MutationLookupError" });
      const entriesAfterRefusedLookup = mutationStorage.size;
      receiptAvailable = true;
      const reobserved = stale.retry();
      expect(mutationStorage.size).toBe(0);
      await expect(reobserved).resolves.toEqual(accepted);
      expect(mutationStorage.size).toBe(0);
      expect(entriesAfterRefusedLookup).toBe(0);

      const second = original.runs.steer({
        ...(await fixture.steerTarget(session.card.session, runId)),
        input: [{ kind: "text", text: steerText }],
      });
      const another = await second;
      expect(second.idempotencyKey).not.toBe(first.idempotencyKey);
      expect(another.userItemId).not.toBe(accepted.userItemId);
      const snapshot = await fixture.client.sessions.snapshot({
        sessionId: session.card.session.id,
      });
      expect(snapshot.info.card.session.historyId).toBe(session.card.session.historyId);
      const history = {
        sessionId: session.card.session.id,
        historyId: session.card.session.historyId,
      };
      await expect(
        fixture.client.items.get({ ...history, itemId: accepted.userItemId }),
      ).rejects.toMatchObject({ data: { code: "item_not_committed" } });
      const waiting = snapshot.items.inputs;
      expect(waiting).toMatchObject(
        [accepted, another].map(({ userItemId }) => ({
          delivery: { userItemId, rootRunId: runId, disposition: "pending" },
          blocks: [{ kind: "text", text: steerText }],
        })),
      );
      const inputQuery = { ...history, userItemId: accepted.userItemId };
      await expect(fixture.client.inputs.get(inputQuery)).resolves.toEqual(waiting[0]);
      await expect(
        fixture.client.inputs.get({ ...inputQuery, historyId: crypto.randomUUID() }),
      ).rejects.toMatchObject({ data: { code: "history_changed" } });
      gate.release.resolve();
      await awaitRun(fixture.client, started);
      const items = await fixture.client.items
        .list({ ...runKey(started), order: "asc", kind: ["user"] })
        .autoPagingToArray();
      expect(items.map(({ id }) => id)).toEqual([
        started.userItemId,
        accepted.userItemId,
        another.userItemId,
      ]);
      expect(items.slice(1)).toMatchObject(
        waiting.map(({ delivery, blocks }) => ({
          body: {
            blocks,
            delivery: {
              ...delivery,
              disposition: "applied",
              observation: "included",
              resolvedAt: expect.any(String),
            },
          },
        })),
      );
      const itemQuery = { ...history, itemId: accepted.userItemId };
      await expect(fixture.client.items.get(itemQuery)).resolves.toMatchObject({
        id: accepted.userItemId,
        runId,
        kind: "user",
        body: { type: "message", blocks: [{ kind: "text", text: steerText }] },
      });
      await expect(
        fixture.client.items.get({ ...itemQuery, historyId: crypto.randomUUID() }),
      ).rejects.toMatchObject({ data: { code: "history_changed" } });
    } finally {
      allowDispatch.resolve();
      gate.release.resolve();
      fixture.providerGate = undefined;
      await Promise.all([original.close(), recovering.close()]);
    }
  }, 30_000);

  it("cancels the run when cancellation closes its model stream", async () => {
    const gate = createProviderGate("E2E_CANCEL");
    fixture.providerGate = gate;
    try {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "HTTP run cancellation",
      });
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(asSessionId(session.card.session.id)),
        input: [{ kind: "text", text: "E2E_CANCEL hold the model request." }],
      });
      const runId = asRunId(started.runId);
      await within(gate.arrived.promise, "the cancel model request");

      const canceled = { kind: "canceled", detail: "HTTP cancellation E2E" };
      const target = {
        sessionId: session.card.session.id,
        historyId: session.card.session.historyId,
        runId,
      };
      const detail = await fixture.client.runs.get(target);
      const { condition } = detail.run.actions.cancel;
      if (!condition) throw new Error("active run omitted its cancel condition");
      await expect(
        fixture.client.runs.cancel({ ...target, condition: condition + "x" }),
      ).rejects.toMatchObject({ data: { code: "condition_stale" } });
      await expect(
        fixture.client.runs.cancel({ ...target, condition, reason: canceled.detail }),
      ).resolves.toMatchObject({ runId, state: "alreadyEnded", outcome: canceled });
      await within(gate.closed.promise, "the canceled provider connection to close");

      await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
        status: "finished",
        outcome: canceled,
      });
      await expect(
        fixture.client.runs
          .get({
            sessionId: session.card.session.id,
            historyId: session.card.session.historyId,
            runId: runId,
          })
          .then(({ run }) => run),
      ).resolves.toMatchObject({
        id: runId,
        status: "finished",
        outcome: canceled,
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("keeps the usage and withdraws temporary content when its session is deleted", async () => {
    const { client } = fixture;
    const started = await client.runs.start({
      target: {
        kind: "new",
        opening: { workspaceId: fixture.workspaceId, title: "Usage outlives history" },
      },
      input: [{ kind: "text", text: "E2E_USAGE keep the usage after deletion." }],
    });
    await awaitRun(client, started);
    const usage = async () =>
      (
        await client.usage.report({
          sessionId: started.sessionId,
          runId: started.runId,
          groupBy: ["session"],
        })
      ).totals;
    const measured = await usage();
    const ledger = await client.usage.report({ groupBy: ["session"] });
    const checkCharges = async () => {
      expect(await usage()).toEqual(measured);
      const current = await client.usage.report({ until: ledger.until, groupBy: ["session"] });
      expect(current.totals).toEqual(ledger.totals);
      expect(current.items).toEqual(ledger.items);
    };
    expect(measured).toMatchObject({ calls: 1, reported: 1 });
    const key = sessionKey(started);
    const exporting = client.history.export({ ...key, format: "archive" });
    const { file } = await exporting;
    expect((await client.content.read(file)).length).toBe(Number(file.bytes));
    const review = await client.history.preview({
      ...key,
      kind: "rollback",
      scope: "history",
      boundary: { position: "beginning" },
    });
    const rollback = client.history.rollback(review);
    const { draft } = await rollback;
    expect(draft?.blocks).toMatchObject([
      { kind: "text", text: "E2E_USAGE keep the usage after deletion." },
    ]);
    const originalDraft = () => client.commands.get({ key: rollback.idempotencyKey });
    await expect(originalDraft()).resolves.toMatchObject({ decision: { value: { draft } } });
    await checkCharges();
    await client.sessions.delete(await fixture.deletionTarget(asSessionId(started.sessionId)));
    await checkCharges();
    await expect(client.content.read(file)).rejects.toMatchObject({ status: 410 });
    const exported = await client.commands.get({ key: exporting.idempotencyKey });
    expect(exported).toMatchObject({
      state: "accepted",
      outcome: "done",
      body: { state: "expired" },
    });
    expect(exported).not.toHaveProperty("decision");
    const removed = await originalDraft();
    expect(removed).toMatchObject({
      state: "accepted",
      outcome: "done",
      decision: { value: { unavailable: "removed" } },
    });
    expect(removed.decision?.value).not.toHaveProperty("draft");
    const replay = await fixture.postRPC(
      "history.rollback",
      { preview: review.preview },
      { commandKey: rollback.idempotencyKey },
    );
    const body = await replay.json();
    expect(body).toMatchObject({ result: { state: "done", value: { unavailable: "removed" } } });
    expect(body).not.toHaveProperty("result.value.draft");
    const expired = await fixture.postRPC(
      "history.export",
      { ...key, format: "archive" },
      { commandKey: exporting.idempotencyKey },
    );
    expect(await expired.json()).toMatchObject({ error: { data: { code: "content_gone" } } });
  }, 30000);

  it("keeps the same evidence and annotation across delivery changes", async () => {
    const gate = createProviderGate("E2E_OBSERVE_FEEDBACK");
    fixture.providerGate = gate;
    const { client } = fixture;
    try {
      const started = await client.runs.start({
        target: { kind: "new", opening: { workspaceId: fixture.workspaceId } },
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the open model request");
      const key = sessionKey(started);
      const read = async () => client.items.get({ ...key, itemId: started.userItemId });
      const item = await read();
      const { evidenceDigest } = item;
      const [role] = await client.bindings.roles({ role: "flame.feedback.v2" }).autoPagingToArray();
      if (!evidenceDigest || !role?.resolved) {
        throw new Error("missing settled evidence or feedback selection");
      }
      const evidence = {
        ...key,
        target: { type: "Item", id: item.id },
        digest: evidenceDigest,
        source: role.resolved,
      };
      const record = client.feedback.record({
        ...evidence,
        payload: { rating: "positive", text: "review while pending" },
      });
      const note = await record;
      expect(note.author.kind).toBe("owner");
      const repeat = await fixture.postRPC(
        "feedback.record",
        { ...evidence, payload: { text: "review while pending", rating: "positive" } },
        { commandKey: record.idempotencyKey },
      );
      expect(await repeat.json()).toMatchObject({ result: { state: "done", value: note } });
      const changed = await fixture.postRPC(
        "feedback.record",
        { ...evidence, payload: { text: "different", rating: "positive" } },
        { commandKey: record.idempotencyKey },
      );
      expect(await changed.json()).toMatchObject({ error: { data: { code: "key_conflict" } } });
      gate.release.resolve();
      await awaitRun(client, started);
      const settled = await read();
      expect(settled.revision).not.toBe(item.revision);
      expect(settled.evidenceDigest).toBe(evidenceDigest);
      const trace = await client.trajectory.list({ ...key, itemId: item.id, kind: "item" });
      expect(trace.items).toMatchObject([{ evidenceDigest, annotations: [note] }]);
      expect((await client.sessions.get(asSessionId(started.sessionId))).annotationCount).toBe("1");
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30000);

  it("forks a visible durable conversation at the selected run boundary", async () => {
    const source = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP fork source",
    });
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(source.card.session.id)),
      input: [{ kind: "text", text: "E2E_FORK preserve this visible turn." }],
    });
    await awaitRun(fixture.client, started);
    const sourceRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(source.card.session.id) })
      .autoPagingToArray();
    const sourceItems = await fixture.client.items
      .list({
        sessionId: source.card.session.id,
        historyId: source.card.session.historyId,
        order: "asc",
      })
      .autoPagingToArray();
    expect(sourceRuns).toHaveLength(1);
    expect(sourceRuns[0]?.rootRunId).toBe(started.runId);
    await expect(
      fixture.client.runs.get({
        sessionId: source.card.session.id,
        historyId: source.card.session.historyId,
        runId: started.runId,
      }),
    ).resolves.toMatchObject({ run: { usage: { calls: 1 } }, localCallsUsed: 1 });
    expect(sourceItems).toHaveLength(2);

    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "sessions" }, { name: "runs" }],
    });

    const review = await fixture.client.history.preview({
      sessionId: source.card.session.id,
      historyId: source.card.session.historyId,
      kind: "fork",
      destination: { workspaceId: source.card.session.workspaceId, title: "HTTP visible fork" },
      boundary: { position: "through", runId: started.runId },
    });
    const charged = (await fixture.client.usage.report({ groupBy: ["session"] })).totals;
    const { session: fork, remap } = await fixture.client.history.fork(review);
    expect((await fixture.client.usage.report({ groupBy: ["session"] })).totals).toEqual(charged);
    const identities = parseJSON(
      new TextDecoder().decode(await fixture.client.content.read(remap)),
    );
    expect(identities).toContainEqual({
      kind: "session",
      original: source.card.session.id,
      copy: fork.id,
    });
    await nextSingleSessionChange(runtimeEvents, "sessions", fork.id);
    const forkChange = await nextInvalidation(runtimeEvents, "runs");
    const forkRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(fork.id) })
      .autoPagingToArray();
    expect(forkRuns).toHaveLength(1);
    expect(forkRuns[0]).toMatchObject({ sessionId: fork.id, status: "finished" });
    expect(forkRuns[0]?.id).not.toBe(started.runId);
    expect(forkChange.ref).toEqual({ type: "Run", id: forkRuns[0]?.id });
    const forkItems = await fixture.client.items
      .list({ sessionId: fork.id, historyId: fork.historyId, order: "asc" })
      .autoPagingToArray();
    expect(forkItems).toHaveLength(2);
    expect(forkItems).toMatchObject([
      {
        kind: "user",
        body: {
          type: "message",
          blocks: [{ kind: "text", text: "E2E_FORK preserve this visible turn." }],
        },
      },
      {
        kind: "assistant",
        body: {
          type: "message",
          blocks: [{ kind: "text", text: "HTTP runtime lifecycle complete." }],
        },
      },
    ]);
    expect(forkItems.every((item) => item.runId === forkRuns[0]?.id)).toBe(true);
  }, 30_000);

  it("round-trips exports, rollback state and aggregate invalidations", async () => {
    const source = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP transfer lifecycle",
    });
    const first = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(source.card.session.id)),
      input: [{ kind: "text", text: "E2E_PLAN preserve this plan in the archive." }],
    });
    await awaitRun(fixture.client, first);
    const calls = await fixture.client.items.list({ ...runKey(first), kind: ["tool"] });
    expect(calls.items).toContainEqual(
      expect.objectContaining({
        state: "settled",
        body: expect.objectContaining({
          type: "tool",
          tool: expect.objectContaining({ name: "set_plan" }),
        }),
      }),
    );
    const second = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(source.card.session.id)),
      input: [{ kind: "text", text: "E2E_TRANSFER remove and restore this turn." }],
    });
    await awaitRun(fixture.client, second);

    const archive = await readArchive(fixture.client, source.card.session.id);
    expect(archive).toMatchObject({
      format: "flame.session",
      revision: PROTOCOL_VERSION,
      session: { id: source.card.session.id, title: "HTTP transfer lifecycle" },
      runs: [{ id: first.runId }, { id: second.runId }],
      plan: {
        steps: [
          { description: "Inspect the runtime contract", status: "completed" },
          { description: "Verify frontend reconciliation", status: "in_progress" },
        ],
      },
    });
    expect(archive.items.length).toBeGreaterThanOrEqual(5);
    const archivedPlan = archive.items.find(
      (item) => item.body.type === "tool" && item.body.tool.name === "set_plan",
    );
    if (archivedPlan?.body.type !== "tool") throw new Error("missing plan tool call");
    expect(archivedPlan.body.tool).not.toHaveProperty("category");
    const invalid = structuredClone(archive);
    const invalidPlan = invalid.items.find((item) => item.id === archivedPlan.id);
    if (invalidPlan?.body.type !== "tool") throw new Error("missing plan tool call");
    Object.assign(invalidPlan.body.tool, { category: "task" });
    await expect(reviewRestore(fixture.client, fixture.workspaceId, invalid)).rejects.toMatchObject(
      { data: { code: "archive_invalid" } },
    );
    await expect(
      reviewRestore(fixture.client, fixture.workspaceId, { ...invalid, revision: "flame.rpc.0" }),
    ).rejects.toMatchObject({ data: { code: "archive_revision" } });
    const markdown = await readMarkdown(fixture.client, source.card.session.id);
    expect(markdown).toContain("# HTTP transfer lifecycle");
    expect(markdown).toContain("E2E_PLAN preserve this plan in the archive.");
    expect(markdown).toContain("E2E_TRANSFER remove and restore this turn.");

    const aggregateTopics = ["sessions", "runs", "requests", "goals", "plan"] as const;
    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: aggregateTopics.map((name) => ({ name, sessionId: source.card.session.id })),
    });

    const rollbackPreview = await fixture.client.history.preview({
      sessionId: source.card.session.id,
      historyId: source.card.session.historyId,
      kind: "rollback",
      scope: "history",
      boundary: { position: "through", runId: first.runId },
    });
    expect(rollbackPreview.affectedRoots).toEqual([second.runId]);
    const charges = async () =>
      (await fixture.client.usage.report({ groupBy: ["session"] })).totals;
    const charged = await charges();
    const rolledBack = await fixture.client.history.rollback(rollbackPreview);
    expect(await charges()).toEqual(charged);
    expect(rolledBack.draft).toMatchObject({
      runId: second.runId,
      blocks: [{ kind: "text", text: "E2E_TRANSFER remove and restore this turn." }],
    });
    const current = (await fixture.client.sessions.get(asSessionId(source.card.session.id))).card
      .session;
    expect(current.historyId).toBe(rolledBack.maintenance.historyId);
    await expect(
      fixture.client.history.operation({
        sessionId: current.id,
        operationId: rolledBack.maintenance.id,
      }),
    ).resolves.toEqual(rolledBack.maintenance);
    expect(
      (await collectSessionChanges(runtimeEvents, aggregateTopics, source.card.session.id)).map(
        (event) => event.topic.name,
      ),
    ).toEqual(aggregateTopics);
    const rolledRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(source.card.session.id) })
      .autoPagingToArray();
    const rolledItems = await fixture.client.items
      .list({
        sessionId: source.card.session.id,
        historyId: current.historyId,
        order: "asc",
      })
      .autoPagingToArray();
    expect(rolledRuns.map((run) => run.id)).toEqual([first.runId]);
    expect(rolledItems.every((item) => item.runId === first.runId)).toBe(true);
    await expect(currentPlan(fixture.client, current.id)).resolves.toMatchObject({
      steps: archive.plan?.steps,
    });

    const imported = await restoreArchive(fixture.client, fixture.workspaceId, archive);
    expect(await charges()).toEqual(charged);
    expect(imported.session.id).toBe(source.card.session.id);
    expect(imported.session.version).not.toBe(current.version);
    expect(
      (await collectSessionChanges(runtimeEvents, aggregateTopics, source.card.session.id)).map(
        (event) => event.topic.name,
      ),
    ).toEqual(aggregateTopics);
    const restoredRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(source.card.session.id) })
      .autoPagingToArray();
    const restoredItems = await fixture.client.items
      .list({
        sessionId: source.card.session.id,
        historyId: imported.session.historyId,
        order: "asc",
      })
      .autoPagingToArray();
    expect(restoredRuns.map((run) => run.id)).toEqual([second.runId, first.runId]);
    expect(restoredItems).toHaveLength(archive.items.length);
    expect(restoredItems.find(({ id }) => id === archivedPlan.id)).toMatchObject({
      kind: "tool",
      body: {
        type: "tool",
        tool: { origin: "builtin", name: "set_plan" },
        arguments: archivedPlan.body.arguments,
      },
    });
    await expect(currentPlan(fixture.client, imported.session.id)).resolves.toMatchObject({
      steps: archive.plan?.steps,
    });

    const continued = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(source.card.session.id)),
      input: [{ kind: "text", text: "E2E_TRANSFER continue after import." }],
    });
    await expect(awaitRun(fixture.client, continued)).resolves.toMatchObject({
      status: "finished",
      outcome: { kind: "completed" },
    });
  }, 30_000);

  it("aggregates durable usage and records a provider-owned assessment", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP usage and feedback",
    });
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        { name: "usage", sessionId: session.card.session.id },
        { name: "trajectory", sessionId: session.card.session.id },
        { name: "feedback", sessionId: session.card.session.id },
      ],
    });
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_USAGE produce metered output." }],
    });
    await awaitRun(fixture.client, started);
    await expect(
      fixture.client.runs
        .get({
          sessionId: session.card.session.id,
          historyId: session.card.session.historyId,
          runId: asRunId(started.runId),
        })
        .then(({ run }) => run),
    ).resolves.toMatchObject({
      model: { provider: "openai-compatible", model: "e2e-model" },
      status: "finished",
    });
    const items = await fixture.client.items.list(runKey(started)).autoPagingToArray();
    const agentItem = items.find((item) => item.kind === "assistant");
    if (!agentItem) throw new Error("metered run omitted its agent item");

    const signals = await collectSessionChanges(
      events,
      ["usage", "trajectory"],
      session.card.session.id,
    );
    for (const signal of signals) {
      expect(signal.ref).toEqual({ type: "Session", id: session.card.session.id });
    }
    const assessment = {
      criteria: { completeness: "partiallyMet", traceability: "met" },
      text: " HTTP feedback marker ",
    };
    const { evidenceDigest } = agentItem;
    const [role] = await fixture.client.bindings
      .roles({ role: "flame.feedback.v2" })
      .autoPagingToArray();
    if (!evidenceDigest || !role?.resolved) throw new Error("Missing evidence or selected source");
    const evidence = {
      ...sessionKey(started),
      target: { type: "Item", id: agentItem.id },
      digest: evidenceDigest,
      source: role.resolved,
    };
    const original = await fixture.client.feedback.record({ ...evidence, payload: assessment });
    await nextSingleSessionChange(events, "feedback", session.card.session.id);
    expect(original).toMatchObject({
      sessionId: session.card.session.id,
      target: { id: agentItem.id, type: "Item" },
      source: { contract: "flame.feedback.v2" },
      payload: assessment,
    });
    const correction = await fixture.client.feedback.record({
      ...evidence,
      payload: { rating: "positive" },
      supersedesId: original.id,
    });
    await nextSingleSessionChange(events, "feedback", session.card.session.id);
    const traces = await fixture.client.trajectory.list({
      ...sessionKey(started),
      itemId: agentItem.id,
      kind: "item",
    });
    expect(traces.items).toMatchObject([
      {
        itemId: agentItem.id,
        runId: started.runId,
        evidenceDigest,
        annotations: [original, correction],
      },
    ]);
    expect(await modelCalls(fixture.client, started)).toMatchObject([
      { state: "completed", runId: started.runId },
    ]);

    const usage = await fixture.client.usage.report({
      sessionId: asSessionId(session.card.session.id),
      groupBy: ["provider", "model"],
    });
    expect(usage.items).toContainEqual(
      expect.objectContaining({
        provider: "openai-compatible",
        model: "e2e-model",
        calls: 1,
      }),
    );
    expect(BigInt(usage.totals.tokens?.input ?? 0)).toBeGreaterThan(0n);
    expect(BigInt(usage.totals.tokens?.output ?? 0)).toBeGreaterThan(0n);
    const summary = await fixture.client.usage.report({
      from: new Date(Date.now() - 30 * 86400000).toISOString(),
      groupBy: ["provider", "model"],
    });
    expect(summary.items).toContainEqual(
      expect.objectContaining({
        provider: "openai-compatible",
        model: "e2e-model",
        calls: expect.any(Number),
      }),
    );
    expect(BigInt(summary.totals.tokens?.input ?? 0)).toBeGreaterThan(0n);
    expect(BigInt(summary.totals.tokens?.output ?? 0)).toBeGreaterThan(0n);
    expect(summary.sessions).toBeGreaterThan(0);
    expect(summary.runs).toBeGreaterThan(0);
    for (const { method, params } of [
      { method: "feedback.record", params: {} },
      { method: "usage.report", params: { model: "no-provider" } },
    ] satisfies Array<{ method: WireMethodName; params: unknown }>) {
      const response = await fixture.postRPC(
        method,
        params,
        wireMethodRequiresIdempotency(method) ? { commandKey: crypto.randomUUID() } : {},
      );
      expect(response.status).toBe(200);
      await expect(response.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
    }
  }, 30_000);
});
