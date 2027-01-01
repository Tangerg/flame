import { installationTarget, operationBinding } from "@/features/plugins/adapters/packages";
import { createServer } from "node:http";
import { realpath } from "node:fs/promises";
import { beforeAll, describe, expect, it, onTestFinished } from "vitest";
import { bindOperations } from "@flame/component-sdk";
import { asSessionId } from "@flame/runtime-client";
import {
  consoleEvents,
  type Surface,
} from "../../../../../plugins/workspace-console/component/channel";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../../../../../plugins/workspace-console/package/io.github.tangerg.flame/contracts/methods.generated";
import { useRuntimeFixture } from "./fixture";
import { awaitRun, within, runKey } from "./observation";

type Packet = {
  type: string;
  document?: number;
  unreachable?: boolean;
  width?: number;
  height?: number;
  scope?: string;
  seq?: number;
  resume?: string;
  data?: string;
  exitCode?: number;
  message?: string;
  code?: string;
  reference?: string;
  title?: string;
  url?: string;
};

function connect(
  url: string,
  origin: string,
  surface: Surface,
  isResumable = surface === "terminal",
) {
  // Node's WebSocket constructor accepts an options object with headers.
  const socket = new WebSocket(url, { headers: { Origin: origin } } as unknown as string[]);
  const opened = Promise.withResolvers<void>();
  const closed = Promise.withResolvers<CloseEvent>();
  const messages = new ReadableStream<Packet>({
    start(controller) {
      const fail = (error: unknown) => {
        controller.error(error);
        socket.close();
      };
      const events = consoleEvents(isResumable, () =>
        fail(new Error(surface + " startup timed out")),
      );
      socket.addEventListener("open", () => opened.resolve());
      socket.addEventListener("message", (event) => {
        try {
          controller.enqueue(events.read(event.data));
        } catch (error) {
          fail(error);
        }
      });
      socket.addEventListener("close", (event) => {
        events.close();
        if (controller.desiredSize !== null) controller.close();
        closed.resolve(event);
      });
      socket.addEventListener("error", () =>
        opened.reject(new Error("workspace channel handshake refused")),
      );
    },
  });
  const reader = messages.getReader();
  async function read(description: string) {
    const result = await reader.read();
    if (result.done) throw new Error("channel closed before " + description);
    if (result.value.type === "error") {
      throw Object.assign(new Error(result.value.message), { code: result.value.code });
    }
    return result.value;
  }
  onTestFinished(async () => {
    socket.close();
    await within(closed.promise, "workspace channel close");
  });
  return {
    opened: opened.promise,
    send: (value: Record<string, unknown>) => socket.send(JSON.stringify(value)),
    closed: closed.promise,
    stop: () => {
      socket.send(JSON.stringify({ type: "stop" }));
      socket.close(1000);
      return within(closed.promise, "workspace channel close");
    },
    async ready() {
      const first = await read(surface + " ready");
      expect(first.type).toBe("ready");
      return first;
    },
    next(predicate: (packet: Packet) => boolean, description: string) {
      async function match() {
        for (;;) {
          const packet = await read(description);
          if (predicate(packet)) return packet;
        }
      }
      return within(match(), description);
    },
  };
}

describe("Workspace Console through the installed package", () => {
  const fixture = useRuntimeFixture({
    packages: ["providers", "workspace-console"],
  });

  let installedID: string;
  beforeAll(async () => {
    const installation = await fixture.packageNamed("flame.workspace-console");
    installedID = installation.id;
    const chrome = process.env.FLAME_WORKSPACE_CONSOLE_TEST_CHROME;
    const configured = chrome
      ? await fixture.client.plugins.configure({
          ...installationTarget(installation),
          inputs: { chrome: { op: "set", value: chrome } },
        })
      : installation;
    await fixture.client.plugins.setEnabled({ ...installationTarget(configured), enabled: true });
    for (const name of [
      "workspace_console_open_terminal",
      "workspace_console_read_terminal",
      "workspace_console_read_browser_page",
    ]) {
      const { identity } = await fixture.awaitTool({ installationId: installation.id }, name);
      await fixture.client.rules.put({
        spec: { tool: identity, scope: "global", subject: { kind: "all" }, decision: "allow" },
      });
    }
  });

  async function ticket(surface: Surface, sessionId?: string) {
    const installation = await fixture.getInstallation(installedID);
    const component = installation.release.components.find(({ id }) => id === surface)!;
    expect(component).toMatchObject({ placement: "workspaceView", material: surface });
    const lifetime = new AbortController();
    onTestFinished(() => lifetime.abort());
    const binding = bindOperations<MethodInputs, MethodOutputs>(
      {
        binding: operationBinding(installation, component),
        runtime: fixture.client,
        signal: lifetime.signal,
        track: (call) => call(lifetime.signal),
      },
      CAPABILITY_JSON,
      { scope: "installation", reference: installation.id },
    );
    const session = sessionId
      ? { id: sessionId }
      : (await fixture.client.sessions.create({ workspaceId: fixture.workspaceId })).card.session;
    const origin = surface === "terminal" ? "wails://localhost" : fixture.baseUrl;
    const input = {
      sessionId: session.id,
      directory: await fixture.workspacePath(fixture.workspaceId),
      project: "",
      origin,
      surface,
    };
    return {
      sessionId: asSessionId(session.id),
      origin,
      input,
      issue: (request: typeof input & { terminal?: string }) =>
        binding.query("flame.workspace-console/channel.v1", request),
    };
  }

  it("checks the session before granting a terminal and requires a complete text opening", async () => {
    const { origin, input, issue } = await ticket("terminal");
    await expect(issue({ ...input, directory: input.directory + "/.." })).rejects.toMatchObject({
      code: "workspace_console_unavailable",
    });
    const { url } = await issue(input);
    const altered = connect(url + "?unexpected=1", origin, "terminal");
    await expect(within(altered.opened, "altered ticket")).rejects.toThrow("refused");
    const socket = connect(url, origin, "terminal");
    await within(socket.opened, "terminal handshake");
    socket.send({ type: "open", width: 80 });
    await expect(socket.next(() => false, "missing height")).rejects.toMatchObject({
      code: "invalid_packet",
    });
    await within(socket.closed, "invalid opening closed");
  });

  async function open(surface: Surface, sessionId?: string, resume?: string) {
    const grant = await ticket(surface, sessionId);
    const { origin } = grant;
    const { url } = await grant.issue(grant.input);
    const wrongOrigin = connect(url, "http://localhost:1", surface);
    await expect(within(wrongOrigin.opened, "cross-origin handshake")).rejects.toThrow("refused");
    const channel = connect(url, origin, surface);
    await within(channel.opened, "workspace channel handshake");
    const duplicate = connect(url, origin, surface);
    await expect(within(duplicate.opened, "ticket reuse")).rejects.toThrow("refused");
    channel.send({
      type: "open",
      resume,
      width: surface === "terminal" ? 77 : 640,
      height: surface === "terminal" ? 39 : 480,
    });
    const ready = await channel.ready();
    return { channel, sessionId: grant.sessionId, resume: ready.resume };
  }

  async function askAgent(sessionId: ReturnType<typeof asSessionId>, text: string, name: string) {
    const opened = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text }],
    });
    await expect(awaitRun(fixture.client, opened)).resolves.toMatchObject({
      outcome: { kind: "completed" },
    });
    const { items } = await fixture.client.items.list({ ...runKey(opened), kind: ["tool"] });
    const receipt = items.find(
      ({ body }) =>
        body.type === "tool" && body.tool.origin === "plugin" && body.tool.name === name,
    );
    if (receipt?.body.type !== "tool") {
      throw new Error("missing workspace tool result: " + JSON.stringify(items));
    }
    return receipt.body;
  }

  const readWithAgent = (
    sessionId: ReturnType<typeof asSessionId>,
    surface: Surface,
    reference: string,
  ) =>
    askAgent(
      sessionId,
      `E2E_DOCK_SHARE ${surface} ${reference}`,
      `workspace_console_read_${surface === "terminal" ? "terminal" : "browser_page"}`,
    );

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
    await expect(within(first.channel.closed, "terminal detached")).resolves.toMatchObject({
      code: 1000,
      wasClean: true,
    });
    await expect(open("terminal", undefined, first.resume)).rejects.toMatchObject({
      code: "resume_denied",
      message: expect.stringContaining("cannot be reconnected"),
    });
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
    const stopped = await within(
      Promise.all([second.channel.closed, resumed.channel.closed]),
      "stopped both terminals",
    );
    for (const close of stopped) {
      expect(close).toMatchObject({ code: 1000, wasClean: true });
    }
    await expect(open("terminal", first.sessionId, first.resume)).rejects.toMatchObject({
      code: "resume_denied",
    });
  }, 30000);

  it("delivers terminal exit before a clean close and retires the reconnect token", async () => {
    const { channel, sessionId, resume } = await open("terminal");
    channel.send({ type: "input", data: "exit 3\r" });
    const exit = await channel.next((packet) => packet.type === "exit", "terminal process exit");
    expect(exit.exitCode).toBe(3);
    await expect(within(channel.closed, "terminal exit close")).resolves.toMatchObject({
      code: 1000,
      wasClean: true,
    });
    await expect(open("terminal", sessionId, resume)).rejects.toMatchObject({
      code: "resume_denied",
    });
  });

  it("runs a real terminal in the session workspace and revokes its live Agent share", async () => {
    const { channel, sessionId } = await open("terminal");
    const expected = "TTY " + (await realpath(await fixture.workspacePath(fixture.workspaceId)));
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
    const other = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const unrelated = await readWithAgent(
      asSessionId(other.card.session.id),
      "terminal",
      reference,
    );
    expect(unrelated.problem?.code).toBe("tool_rejected");
    expect(JSON.stringify(unrelated)).not.toContain(expected);
    channel.send({ type: "share" });
    await expect(channel.next(() => false, "missing share decision")).rejects.toMatchObject({
      code: "invalid_packet",
    });
    const readable = await readWithAgent(sessionId, "terminal", reference);
    expect(readable.problem).toBeUndefined();
    expect(JSON.stringify(readable)).toContain(expected);

    channel.send({ type: "share", enabled: false });
    await channel.next(
      (packet) => packet.type === "shared" && !packet.reference,
      "shared terminal revocation",
    );
    const revoked = await readWithAgent(sessionId, "terminal", reference);
    expect(revoked.problem?.code).toBe("tool_rejected");
    expect(JSON.stringify(revoked)).toContain("nothing open or shared by this name");
    expect(JSON.stringify(revoked)).not.toContain(expected);
    await expect(channel.stop()).resolves.toMatchObject({ code: 1000, wasClean: true });
  }, 30_000);

  it("shows a terminal of the Agent to a person who answers its program", async () => {
    const { sessionId, origin, input, issue } = await ticket("terminal");
    const { problem, structured } = await askAgent(
      sessionId,
      "E2E_AGENT_TERMINAL",
      "workspace_console_open_terminal",
    );
    expect(problem).toBeUndefined();
    const { terminal } = structured as { terminal: string };
    const { url } = await issue({ ...input, terminal });
    const channel = connect(url, origin, "terminal", false);
    await within(channel.opened, "Agent terminal handshake");
    channel.send({ type: "open", width: 90, height: 30 });
    await channel.ready();
    const shows = (text: string) =>
      channel.next((packet) => {
        if (packet.type !== "screen") return false;
        channel.send({ type: "ack", seq: packet.seq });
        return Boolean(packet.data?.includes(text));
      }, text);
    expect(await shows("Which station?")).toMatchObject({ width: 90, height: 30 });
    channel.send({ type: "input", data: "Ningbo\r" });
    await shows("Tides for Ningbo");
    const exit = await channel.next((packet) => packet.type === "exit", "the program's exit");
    expect(exit.exitCode).toBe(3);
  });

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
        if (request.url === "/unavailable") {
          response.destroy();
          return;
        }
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
      channel.send({ type: "move", ...point, buttons: 0, count: 0, modifiers: 0 });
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
      channel.send({ type: "down", ...point, modifiers: 0, buttons: 1, count: 1 });
      channel.send({ type: "up", ...point, modifiers: 0, buttons: 0, count: 1 });
      await within(clicked.promise, "actual page click");
      channel.send({ type: "down", ...point, modifiers: 0, button: 2, buttons: 2, count: 1 });
      channel.send({ type: "up", ...point, modifiers: 0, button: 2, buttons: 0, count: 1 });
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
      expect(readable.problem).toBeUndefined();
      expect(JSON.stringify(readable)).toContain("Open evidence");
      channel.send({
        type: "key",
        document: rendered.document,
        key: "r",
        data: "KeyR",
        modifiers: 0,
      });
      await within(routed.promise, "same-document navigation");
      const afterRoute = await readWithAgent(sessionId, "browser", reference);
      expect(afterRoute.problem?.code).toBe("tool_rejected");
      const route = await channel.next(
        (packet) => packet.type === "frame" && packet.url === url + "private",
        "route change without repaint",
      );
      expect(route.document).not.toBe(rendered.document);
      channel.send({ type: "down", ...point, modifiers: 0, buttons: 1, count: 1 });
      await expect(channel.next(() => false, "reject stale click")).rejects.toMatchObject({
        code: "stale_document",
        message: expect.stringContaining("page changed"),
      });
      channel.send({ type: "share", enabled: true, document: route.document });
      const fresh = await channel.next((packet) => packet.type === "shared", "new route share");
      if (!fresh.reference || fresh.reference === reference) {
        throw new Error("expected a new grant for the current route");
      }
      channel.send({ type: "navigate", url: url + "next" });
      await channel.next(
        (packet) =>
          packet.type === "frame" &&
          packet.url === url + "next" &&
          packet.document !== route.document,
        "new document",
      );
      channel.send({
        type: "down",
        ...point,
        modifiers: 0,
        document: route.document,
        buttons: 1,
        count: 1,
      });
      await expect(channel.next(() => false, "reject previous document")).rejects.toMatchObject({
        code: "stale_document",
        message: expect.stringContaining("page changed"),
      });
      const revoked = await readWithAgent(sessionId, "browser", fresh.reference);
      expect(revoked.problem?.code).toBe("tool_rejected");
      expect(JSON.stringify(revoked)).toContain("nothing open or shared by this name");
      channel.send({ type: "watch", enabled: false });
      channel.send({ type: "navigate", url: url + "unavailable" });
      await expect(channel.next(() => false, "interrupted navigation")).rejects.toMatchObject({
        code: "navigation_failed",
      });
      channel.send({ type: "watch", enabled: true });
      const failed = await channel.next(
        (packet) => packet.type === "frame" && !!packet.unreachable,
        "failed page on return to the browser",
      );
      expect(failed.url).toBe(url + "unavailable");
      channel.send({ type: "navigate", url });
      const recovered = await channel.next(
        (packet) => packet.type === "frame" && packet.url === url,
        "visible page after navigation failure",
      );
      expect(recovered.document).not.toBe(failed.document);
      expect(recovered.unreachable).toBeFalsy();
      await expect(channel.stop()).resolves.toMatchObject({ code: 1000, wasClean: true });
    },
    35_000,
  );
});
