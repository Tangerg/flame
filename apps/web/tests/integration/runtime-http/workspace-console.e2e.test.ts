import { createServer } from "node:http";
import { realpath } from "node:fs/promises";
import { beforeAll, describe, expect, it, onTestFinished } from "vitest";
import { bindOperations } from "@flame/component-sdk";
import { asSessionId } from "@flame/runtime-client";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../../../../../plugins/workspace-console/package/io.github.tangerg.flame/contracts/methods.generated";
import { useRuntimeFixture } from "./fixture";
import { collectRunEvents, originalOpeningEvents, within } from "./observation";

type Packet = {
  type: string;
  document?: number;
  width?: number;
  height?: number;
  scope?: string;
  seq?: number;
  resume?: string;
  data?: string;
  message?: string;
  reference?: string;
  title?: string;
  url?: string;
};

function connect(url: string, origin: string) {
  // Node's WebSocket constructor accepts an options object with headers.
  const socket = new WebSocket(url, { headers: { Origin: origin } } as unknown as string[]);
  const opened = Promise.withResolvers<void>();
  const closed = Promise.withResolvers<void>();
  const messages = new ReadableStream<Packet>({
    start(controller) {
      socket.addEventListener("open", () => opened.resolve());
      socket.addEventListener("message", (event) =>
        controller.enqueue(JSON.parse(String(event.data)) as Packet),
      );
      socket.addEventListener("close", () => {
        controller.close();
        closed.resolve();
      });
      socket.addEventListener("error", () =>
        opened.reject(new Error("workspace channel handshake refused")),
      );
    },
  });
  const reader = messages.getReader();
  onTestFinished(() => {
    socket.close();
    return within(closed.promise, "workspace channel close");
  });
  return {
    opened: opened.promise,
    send: (value: Record<string, unknown>) => socket.send(JSON.stringify(value)),
    closed: closed.promise,
    close: () => {
      socket.close();
      return within(closed.promise, "workspace channel close");
    },
    async next(predicate: (packet: Packet) => boolean, description: string) {
      for (;;) {
        const result = await within(reader.read(), description);
        if (result.done) throw new Error("channel closed before " + description);
        if (result.value.type === "error") throw new Error(result.value.message);
        if (predicate(result.value)) return result.value;
      }
    },
  };
}

describe("Workspace Console through the installed package", () => {
  const fixture = useRuntimeFixture("workspace-console", {
    packages: ["providers", "workspace-console"],
  });

  let installedID: string;
  beforeAll(async () => {
    const installation = (await fixture.client.plugins.list()).data.find(
      ({ selected }) => selected.name === "flame.workspace-console",
    );
    if (!installation) throw new Error("Workspace Console was not distributed");
    installedID = installation.id;
    const chrome = process.env.FLAME_WORKSPACE_CONSOLE_TEST_CHROME;
    if (chrome) {
      await fixture.client.plugins.configure({
        installationId: installation.id,
        digest: installation.selected.digest,
        valueChanges: { chrome: { type: "set", value: chrome } },
        skillChanges: {},
        serverChanges: {},
      });
    }
    await fixture.client.plugins.setEnablement({ installationId: installation.id, enabled: true });
    const server = {
      origin: { type: "installation", installationId: installation.id },
      name: "workspace_console",
    } as const;
    await fixture.awaitMCPTools(server, (tools) => tools.length === 2);
    for (const name of ["read_terminal", "read_browser_page"]) {
      await fixture.client.approval.setRule({
        tool: { type: "mcp", server, name },
        scope: "global",
        subject: { type: "all" },
        decision: "allow",
      });
    }
  });

  async function open(surface: "terminal" | "browser", sessionId?: string, resume?: string) {
    const installation = await fixture.getInstallation(installedID);
    expect(installation.selected.components.map(({ id }) => id).sort()).toEqual([
      "browser",
      "terminal",
    ]);
    expect(installation.selected.components.find(({ id }) => id === surface)).toMatchObject({
      placement: "workspaceView",
      material: surface,
    });
    const contribution = installation.selected.contributions.find(({ id }) => id === "console");
    if (!contribution) throw new Error("Workspace Console has no callable contribution");
    const lifetime = new AbortController();
    onTestFinished(() => lifetime.abort());
    const binding = bindOperations<MethodInputs, MethodOutputs>(
      {
        binding: {
          installationId: installation.id,
          digest: installation.selected.digest,
          contribution: contribution.id,
          contract: contribution.contract,
        },
        runtime: fixture.client,
        signal: lifetime.signal,
        track: (call) => call(lifetime.signal),
      },
      CAPABILITY_JSON,
      { scope: "installation", reference: installation.id },
    );
    const session = sessionId
      ? { id: sessionId }
      : await fixture.client.sessions.create({ workspace: { path: fixture.root } });
    const origin = surface === "terminal" ? "wails://localhost" : fixture.baseUrl;
    const { url } = await binding.query("flame.workspace-console/channel.v1", {
      sessionId: session.id,
      directory: fixture.root,
      project: "",
      origin,
      surface,
    });
    const wrongOrigin = connect(url, "http://localhost:1");
    await expect(within(wrongOrigin.opened, "cross-origin handshake")).rejects.toThrow("refused");
    const channel = connect(url, origin);
    await within(channel.opened, "workspace channel handshake");
    const duplicate = connect(url, origin);
    await expect(within(duplicate.opened, "ticket reuse")).rejects.toThrow("refused");
    channel.send({
      type: "open",
      resume,
      width: surface === "terminal" ? 77 : 640,
      height: surface === "terminal" ? 39 : 480,
      scale: surface === "browser" ? 2 : undefined,
    });
    const ready = await channel.next((packet) => packet.type === "ready", surface + " ready");
    return { channel, sessionId: asSessionId(session.id), resume: ready.resume };
  }

  async function readWithAgent(
    sessionId: ReturnType<typeof asSessionId>,
    surface: string,
    reference: string,
  ) {
    const opened = await fixture.client.runs.start({
      sessionId,
      input: [{ type: "text", text: "E2E_DOCK_SHARE " + surface + " " + reference }],
    });
    const name =
      surface === "terminal"
        ? "workspace_console_read_terminal"
        : "workspace_console_read_browser_page";
    const events = await collectRunEvents(originalOpeningEvents(opened));
    const receipt = events.find(
      ({ event }) =>
        event.type === "item.completed" &&
        event.item.type === "toolCall" &&
        event.item.tool.name === name,
    )?.event;
    if (receipt?.type !== "item.completed" || receipt.item.type !== "toolCall") {
      const evidence = events
        .map(({ event }) => {
          if (event.type === "item.completed" && event.item.type === "toolCall") {
            return { tool: event.item.tool.name, error: event.item.error?.detail };
          }
          return event.type === "segment.finished" ? { segment: event.run.status } : undefined;
        })
        .filter((value) => value !== undefined);
      throw new Error(
        "the model did not receive the Workspace Console tool result: " + JSON.stringify(evidence),
      );
    }
    return receipt.item;
  }

  async function until(
    channel: ReturnType<typeof connect>,
    description: string,
    ...expected: string[]
  ) {
    let output = "";
    let firstSeq: number | undefined;
    const last = await channel.next((packet) => {
      if (packet.type !== "output" || !packet.data) return false;
      firstSeq ??= packet.seq;
      channel.send({ type: "ack", seq: packet.seq });
      output += Buffer.from(packet.data, "base64").toString();
      return expected.every((target) => output.includes(target));
    }, description);
    return { output, firstSeq, lastSeq: last.seq };
  }

  it("separates PTYs and resumes only the detached terminal with ordered output", async () => {
    const first = await open("terminal");
    const second = await open("terminal", first.sessionId);
    if (!first.resume) throw new Error("missing terminal reconnect token");
    expect(first.resume).not.toBe(second.resume);
    const marker = "REATTACHED-" + crypto.randomUUID();
    const run = (channel: ReturnType<typeof connect>, script: string) =>
      channel.send({ type: "input", data: script + "\r" });
    run(first.channel, "export FLAME_CHECK=" + marker + "; printf '\\n%s%s\\n' SET TLED");
    const original = await until(first.channel, "first terminal command", "SETTLED");
    first.channel.send({ type: "detach" });
    await within(first.channel.closed, "terminal detached");
    await expect(open("terminal", undefined, first.resume)).rejects.toThrow(
      "cannot be reconnected",
    );
    const resumed = await open("terminal", first.sessionId, first.resume);
    run(second.channel, "printf '\\n%s%s\\n' OTHER- \"$FLAME_CHECK\"; printf '%s%s\\n' SEC OND");
    expect((await until(second.channel, "second terminal command", "SECOND")).output).not.toContain(
      marker,
    );
    run(resumed.channel, "printf '%300000s' x; printf '\\nRESUMED-%s\\n' \"$FLAME_CHECK\"");
    const continued = await until(
      resumed.channel,
      "output after the delivery window",
      "RESUMED-" + marker,
    );
    expect(continued.firstSeq).toBe(original.lastSeq! + 1);
    expect(continued.output.includes(" ".repeat(299999) + "x")).toBe(true);
    second.channel.send({ type: "stop" });
    resumed.channel.send({ type: "stop" });
    await within(
      Promise.all([second.channel.closed, resumed.channel.closed]),
      "stopped both terminals",
    );
  }, 30000);

  it("runs a real terminal in the session workspace and revokes its live Agent share", async () => {
    const { channel, sessionId } = await open("terminal");
    const expected = "TTY " + (await realpath(fixture.root));
    channel.send({
      type: "input",
      data: "printf '\\n%s %s\\n' TTY \"$(pwd -P)\"; stty size; false\r",
    });
    await until(
      channel,
      "the PTY's working directory, size and failed command status",
      expected,
      "39 77",
      "\x1b]133;D;1\x07",
    );

    channel.send({ type: "share", enabled: true });
    const { reference } = await channel.next(
      (packet) => packet.type === "shared",
      "live terminal share",
    );
    if (!reference) throw new Error("the workspace share omitted its reference");
    const readable = await readWithAgent(sessionId, "terminal", reference);
    expect(readable.error).toBeUndefined();
    expect(JSON.stringify(readable)).toContain(expected);

    channel.send({ type: "share", enabled: false });
    await channel.next(
      (packet) => packet.type === "shared" && !packet.reference,
      "shared terminal revocation",
    );
    const later = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
    const revoked = await readWithAgent(asSessionId(later.id), "terminal", reference);
    expect(revoked.error?.type).toBe("tool_rejected");
    expect(JSON.stringify(revoked)).toContain("live share is unavailable");
    expect(JSON.stringify(revoked)).not.toContain(expected);
    await channel.close();
  }, 30_000);

  it.runIf(Boolean(process.env.FLAME_WORKSPACE_CONSOLE_TEST_CHROME))(
    "renders a real local page, forwards pointer input and shares the live document",
    async () => {
      const started = Promise.withResolvers<void>();
      const clicked = Promise.withResolvers<void>();
      const hovered = Promise.withResolvers<void>();
      const menu = Promise.withResolvers<void>();
      const routed = Promise.withResolvers<void>();
      const listening = Promise.withResolvers<number>();
      const website = createServer((request, response) => {
        if (request.url === "/routed") {
          response.writeHead(204).end();
          routed.resolve();
          return;
        }
        if (request.url === "/menu") {
          response.writeHead(204).end();
          menu.resolve();
          return;
        }
        if (request.url === "/hover") {
          response.writeHead(204).end();
          hovered.resolve();
          return;
        }
        if (request.url === "/ready" || request.url === "/clicked") {
          response.writeHead(204).end();
          (request.url === "/ready" ? started : clicked).resolve();
          return;
        }
        response.setHeader("Content-Type", "text/html; charset=utf-8");
        response.end(
          '<title>Dock evidence</title><button style="width:120px;height:48px" onmouseover="fetch(\'/hover\')" onclick="fetch(\'/clicked\')">Open evidence</button><script>document.onkeydown=e=>{if(e.key==="r"){history.pushState({}, "", "/private");fetch("/routed")}};document.oncontextmenu=e=>{e.preventDefault();getSelection().selectAllChildren(e.target);fetch("/menu")};console.error("page diagnostic");fetch("/ready")</script>',
        );
      });
      website.listen(0, "127.0.0.1", () => {
        const address = website.address();
        if (address && typeof address === "object") listening.resolve(address.port);
      });
      onTestFinished(
        () =>
          new Promise<void>((resolve, reject) => {
            website.close((error) => (error ? reject(error) : resolve()));
            website.closeAllConnections();
          }),
      );

      const { channel, sessionId } = await open("browser");
      const url = "http://127.0.0.1:" + (await within(listening.promise, "test website")) + "/";
      channel.send({ type: "watch", enabled: true });
      channel.send({ type: "navigate", url });
      await within(started.promise, "page script after navigation");
      const rendered = await channel.next(
        (packet) => packet.type === "frame" && packet.url === url && Boolean(packet.title),
        "rendered browser frame",
      );
      expect(rendered.title).toBe("Dock evidence");
      expect(Buffer.from(rendered.data ?? "", "base64").subarray(0, 2)).toEqual(
        Buffer.from([0xff, 0xd8]),
      );
      expect(rendered.document).toBeGreaterThan(0);
      expect([rendered.width, rendered.height]).toEqual([640, 480]);
      const point = {
        x: 40,
        y: 28,
        document: rendered.document,
        width: rendered.width,
        height: rendered.height,
      };
      channel.send({ type: "move", ...point });
      await within(hovered.promise, "page hover");
      channel.send({ type: "inspect", ...point });
      const details = await channel.next((packet) => packet.scope === "inspect", "picked element");
      expect(JSON.parse(details.data!)).toMatchObject({ tag: "button", text: "Open evidence" });
      channel.send({ type: "diagnostics", document: rendered.document });
      const issues = await channel.next(
        (packet) => packet.scope === "diagnostics",
        "console errors",
      );
      expect(issues.data).toContain("page diagnostic");
      channel.send({ type: "down", ...point, buttons: 1, count: 1 });
      channel.send({ type: "up", ...point, buttons: 0, count: 1 });
      await within(clicked.promise, "actual page click");
      channel.send({ type: "down", ...point, button: 2, buttons: 2, count: 1 });
      channel.send({ type: "up", ...point, button: 2, buttons: 0, count: 1 });
      await within(menu.promise, "page context menu");
      channel.send({ type: "selection", document: rendered.document });
      const selection = await channel.next(
        (packet) => packet.scope === "selection",
        "selected page text",
      );
      expect(selection.data).toBe("Open evidence");
      channel.send({ type: "share", enabled: true, document: rendered.document });
      const { reference } = await channel.next(
        (packet) => packet.type === "shared",
        "live browser share",
      );
      if (!reference) throw new Error("the shared browser omitted its reference");
      const readable = await readWithAgent(sessionId, "browser", reference);
      expect(readable.error).toBeUndefined();
      expect(JSON.stringify(readable)).toContain("Open evidence");
      channel.send({ type: "key", document: rendered.document, key: "r", data: "KeyR" });
      await within(routed.promise, "same-document navigation");
      const freshSession = await fixture.client.sessions.create({
        workspace: { path: fixture.root },
      });
      const afterRoute = await readWithAgent(asSessionId(freshSession.id), "browser", reference);
      expect(afterRoute.error?.type).toBe("tool_rejected");
      const route = await channel.next(
        (packet) => packet.type === "frame" && packet.url === url + "private",
        "route change without repaint",
      );
      expect(route.document).not.toBe(rendered.document);
      channel.send({ type: "down", ...point, buttons: 1, count: 1 });
      await expect(channel.next(() => false, "reject stale click")).rejects.toThrow("page changed");
      channel.send({ type: "share", enabled: true, document: route.document });
      const fresh = await channel.next((packet) => packet.type === "shared", "new route share");
      if (!fresh.reference || fresh.reference === reference)
        throw new Error("expected a new grant for the current route");
      channel.send({ type: "navigate", url: url + "next" });
      await channel.next(
        (packet) =>
          packet.type === "frame" &&
          packet.url === url + "next" &&
          packet.document !== route.document,
        "new document",
      );
      channel.send({ type: "down", ...point, document: route.document, buttons: 1, count: 1 });
      await expect(channel.next(() => false, "reject previous document")).rejects.toThrow(
        "page changed",
      );
      const later = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
      const revoked = await readWithAgent(asSessionId(later.id), "browser", fresh.reference);
      expect(revoked.error?.type).toBe("tool_rejected");
      expect(JSON.stringify(revoked)).toContain("live share is unavailable");
      await channel.close();
    },
    35_000,
  );
});
