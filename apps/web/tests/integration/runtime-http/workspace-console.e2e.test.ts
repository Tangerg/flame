import { installationTarget, operationBinding } from "@/features/plugins/application/packages";
import { createServer } from "node:http";
import { realpath } from "node:fs/promises";
import { beforeAll, describe, expect, it, onTestFinished } from "vitest";
import { bindOperations } from "@flame/component-sdk";
import { asSessionId } from "@flame/runtime-client";
import {
  type ConsoleEvent,
  readEvent,
  type Size,
} from "../../../../../plugins/workspace-console/component/channel";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../../../../../plugins/workspace-console/package/io.github.tangerg.flame/contracts/methods.generated";
import { useRuntimeFixture } from "./fixture";
import { awaitRun, observeInvalidation, runKey, watchCatalog, within } from "./observation";

type Surface = "terminal" | "browser";
type EventOf<Type extends ConsoleEvent["type"]> = Extract<ConsoleEvent, { type: Type }>;

const WINDOW: Size = { width: 77, height: 39 };

function connect(url: string, origin: string) {
  // Node's WebSocket constructor accepts an options object with headers.
  const socket = new WebSocket(url, { headers: { Origin: origin } } as unknown as string[]);
  const opened = Promise.withResolvers<void>();
  const closed = Promise.withResolvers<CloseEvent>();
  const events = new ReadableStream<ConsoleEvent>({
    start(controller) {
      socket.addEventListener("open", () => opened.resolve());
      socket.addEventListener("message", ({ data }) => {
        try {
          controller.enqueue(readEvent(data));
        } catch (error) {
          controller.error(error);
          socket.close();
        }
      });
      socket.addEventListener("close", (event) => {
        if (controller.desiredSize !== null) controller.close();
        closed.resolve(event);
      });
      socket.addEventListener("error", () =>
        opened.reject(new Error("workspace channel handshake refused")),
      );
    },
  });
  const reader = events.getReader();
  const send = (value: Record<string, unknown>) => socket.send(JSON.stringify(value));
  const leave = () => {
    socket.close(1000);
    return within(closed.promise, "workspace channel close");
  };
  onTestFinished(async () => {
    await leave();
  });

  let written = "";
  async function read(description: string) {
    const { done, value } = await reader.read();
    if (done) throw new Error("channel closed before " + description);
    if (value.type === "output") {
      if (value.start) written = "";
      written += Buffer.from(value.data ?? "", "base64").toString();
      send({ type: "ack", seq: value.seq });
    }
    return value;
  }
  function next<Type extends ConsoleEvent["type"]>(
    type: Type,
    description: string,
    matches: (event: EventOf<Type>) => boolean = () => true,
  ) {
    async function match() {
      for (;;) {
        const event = await read(description);
        if (event.type === type && matches(event as EventOf<Type>)) return event as EventOf<Type>;
        if (event.type === "error") throw new Error(event.code + ": " + event.message);
      }
    }
    return within(match(), description);
  }
  /** Waits until a terminal has shown all of this, and returns all that it was given. */
  async function shows(...expected: string[]) {
    async function match() {
      while (!expected.every((text) => written.includes(text))) {
        await read(expected.join(", "));
      }
      return written;
    }
    return within(match(), expected.join(", "));
  }
  return {
    opened: opened.promise,
    closed: closed.promise,
    send,
    next,
    shows,
    leave,
    types: (data: string) => send({ type: "input", data }),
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

  /** The view of one surface in a session, which is a new one unless given. */
  async function enter(surface: Surface, session?: string) {
    const installation = await fixture.getInstallation(installedID);
    const component = installation.release.components.find(({ id }) => id === surface)!;
    expect(component).toMatchObject({ placement: "workspaceView", material: surface });
    const lifetime = new AbortController();
    onTestFinished(() => lifetime.abort());
    const source = operationBinding(installation, component)!;
    const { query, command } = bindOperations<MethodInputs, MethodOutputs>(
      {
        binding: source,
        runtime: fixture.client,
        signal: lifetime.signal,
        track: (call) => call(lifetime.signal),
      },
      CAPABILITY_JSON,
      { scope: "installation", reference: installation.id },
    );
    const sessionId = asSessionId(
      session ??
        (await fixture.client.sessions.create({ workspaceId: fixture.workspaceId })).card.session
          .id,
    );
    const place = {
      sessionId,
      directory: await fixture.workspacePath(fixture.workspaceId),
      project: "",
    };
    const origin = surface === "terminal" ? "wails://localhost" : fixture.baseUrl;
    const shells = async () =>
      (await query("flame.workspace-console/terminals.v1", { sessionId })).shells;
    const address = async (terminal?: string) =>
      (await query("flame.workspace-console/channel.v1", { ...place, origin, terminal })).url;
    return {
      sessionId,
      place,
      origin,
      command,
      shells,
      address,
      open: async () => (await command("flame.workspace-console/open.v1", place)).terminal,
      async show(terminal: string | undefined, size: Size) {
        const channel = connect(await address(terminal), origin);
        await within(channel.opened, surface + " handshake");
        channel.send({ type: "open", ...size });
        await channel.next("ready", surface + " ready");
        return channel;
      },
      /** Waits for a list of terminals. Call it before the change that leads to it. */
      async awaitShells(description: string, isExpected: (open: number) => boolean) {
        const { events } = await watchCatalog(fixture.client, {
          topics: [{ name: "contribution", source }],
        });
        return () =>
          observeInvalidation(
            events,
            description,
            async () => isExpected((await shells()).length) || undefined,
          );
      },
    };
  }

  it("opens a terminal only for its session, its origin and a complete request", async () => {
    const { place, origin, command, open, address } = await enter("terminal");
    await expect(
      command("flame.workspace-console/open.v1", {
        ...place,
        directory: place.directory + "/..",
      }),
    ).rejects.toMatchObject({ code: "workspace_console_unavailable" });
    const terminal = await open();
    const stranger = await enter("terminal");
    await expect(stranger.address(terminal)).rejects.toMatchObject({
      code: "workspace_console_unavailable",
    });

    const url = await address(terminal);
    for (const [refused, from] of [
      [url + "?unexpected=1", origin],
      [url, "http://localhost:1"],
    ] as const) {
      await expect(within(connect(refused, from).opened, "refused handshake")).rejects.toThrow(
        "refused",
      );
    }
    const channel = connect(url, origin);
    await within(channel.opened, "terminal handshake");
    await expect(within(connect(url, origin).opened, "ticket reuse")).rejects.toThrow("refused");
    channel.send({ type: "open", width: 80 });
    await expect(channel.next("error", "missing height")).resolves.toMatchObject({
      code: "invalid_packet",
    });
    await within(channel.closed, "invalid opening closed");
  });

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

  it("keeps a terminal's program and its output for the next view", async () => {
    const { open, show } = await enter("terminal");
    const terminal = await open();
    const before = await show(terminal, WINDOW);
    before.types("seq 1 300000; echo DO''NE; cat\r");
    await before.shows("1000\r\n");
    await before.leave();

    const after = await show(terminal, WINDOW);
    const numbers = (await after.shows("DONE")).match(/\d+(?=\r\n)/g)!;
    expect(numbers.slice(-100_000)).toEqual(
      Array.from({ length: 100_000 }, (_, at) => String(200_001 + at)),
    );
    after.types("still here\r");
    await after.shows("still here\r\nstill here");
  }, 30_000);

  it("gives a terminal the size and the keys of the window used last", async () => {
    const { open, show } = await enter("terminal");
    const terminal = await open();
    const here = await show(terminal, WINDOW);
    const there = await show(terminal, { width: 100, height: 30 });
    here.types("echo FROM''-HERE\r");
    there.types("stty size\r");
    await here.shows("30 100");
    here.send({ type: "resize", ...WINDOW });
    here.types("stty size\r");
    expect(await there.shows("39 77")).not.toContain("FROM-HERE");
  });

  it("closes a terminal by itself once its shell has ended or nobody used it", async () => {
    const { open, show, awaitShells } = await enter("terminal");
    const used = await show(await open(), WINDOW);
    const unused = await show(await open(), WINDOW);
    const oneIsLeft = await awaitShells("the ended shell gone", (open) => open === 1);
    used.types("exit 3\r");
    await expect(used.next("exit", "terminal process exit")).resolves.toMatchObject({
      exitCode: 3,
    });
    await expect(within(used.closed, "terminal exit close")).resolves.toMatchObject({
      code: 1000,
      wasClean: true,
    });
    await oneIsLeft();
    const noneIsLeft = await awaitShells("the unused shell gone", (open) => open === 0);
    await unused.leave();
    await noneIsLeft();
  });

  it("asks before it ends a program together with its terminal", async () => {
    const { open, show, command, shells } = await enter("terminal");
    const terminal = await open();
    const close = () => command("flame.workspace-console/close.v1", { terminal, idle: true });
    const channel = await show(terminal, WINDOW);
    channel.types("cat\r");
    channel.types("still here\r");
    await channel.shows("still here\r\nstill here");
    await expect(close()).resolves.toMatchObject({ busy: true });
    channel.types("\x04echo BA''CK\r");
    await channel.shows("BACK");
    await expect(close()).resolves.toMatchObject({ busy: false });
    expect(await shells()).toEqual([]);
  });

  it("runs a real terminal in the session workspace and revokes its live Agent share", async () => {
    const { sessionId, open, show } = await enter("terminal");
    const channel = await show(await open(), WINDOW);
    const expected = "TTY " + (await realpath(await fixture.workspacePath(fixture.workspaceId)));
    channel.types("printf '\\n%s %s\\n' TTY \"$(pwd -P)\"; stty size; false\r");
    await channel.shows(expected, "39 77", "\x1b]133;D;1\x07");

    channel.send({ type: "share", enabled: true });
    const { reference } = await channel.next("shared", "live terminal share");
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
    await expect(channel.next("error", "missing share decision")).resolves.toMatchObject({
      code: "invalid_packet",
    });
    const readable = await readWithAgent(sessionId, "terminal", reference);
    expect(readable.problem).toBeUndefined();
    expect(JSON.stringify(readable)).toContain(expected);

    channel.send({ type: "share", enabled: false });
    await channel.next("shared", "shared terminal revocation", ({ reference }) => !reference);
    const revoked = await readWithAgent(sessionId, "terminal", reference);
    expect(revoked.problem?.code).toBe("tool_rejected");
    expect(JSON.stringify(revoked)).toContain("no terminal open or shared by this name");
    expect(JSON.stringify(revoked)).not.toContain(expected);
  }, 30_000);

  it("shows a terminal of the Agent to a person who answers its program", async () => {
    const { sessionId, show } = await enter("terminal");
    const { problem, structured } = await askAgent(
      sessionId,
      "E2E_AGENT_TERMINAL",
      "workspace_console_open_terminal",
    );
    expect(problem).toBeUndefined();
    const { terminal } = structured as { terminal: string };
    const channel = await show(terminal, WINDOW);
    await channel.shows("Which station?");
    channel.types("Ningbo\r");
    await channel.shows("Tides for Ningbo");
    await expect(channel.next("exit", "the program's exit")).resolves.toMatchObject({
      exitCode: 3,
    });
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

      const { sessionId, show } = await enter("browser");
      const channel = await show(undefined, { width: 640, height: 480 });
      const url = "http://127.0.0.1:" + (await within(listening.promise, "test website")) + "/";
      channel.send({ type: "watch", enabled: true });
      channel.send({ type: "navigate", url });
      await within(started.promise, "page script after navigation");
      const rendered = await channel.next(
        "frame",
        "rendered browser frame",
        (frame) => frame.url === url && Boolean(frame.title),
      );
      expect(rendered.title).toBe("Dock evidence");
      expect(Buffer.from(rendered.data, "base64").subarray(0, 2)).toEqual(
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
      const captured = (scope: EventOf<"snapshot">["scope"]) =>
        channel.next("snapshot", scope, (snapshot) => snapshot.scope === scope);
      const details = await captured("inspect");
      expect(JSON.parse(details.data!)).toMatchObject({ tag: "button", text: "Open evidence" });
      channel.send({ type: "diagnostics", document: rendered.document });
      const issues = await captured("diagnostics");
      expect(issues.data).toContain("page diagnostic");
      channel.send({ type: "down", ...point, modifiers: 0, buttons: 1, count: 1 });
      channel.send({ type: "up", ...point, modifiers: 0, buttons: 0, count: 1 });
      await within(clicked.promise, "actual page click");
      channel.send({ type: "down", ...point, modifiers: 0, button: 2, buttons: 2, count: 1 });
      channel.send({ type: "up", ...point, modifiers: 0, button: 2, buttons: 0, count: 1 });
      await within(menu.promise, "page context menu");
      channel.send({ type: "selection", document: rendered.document });
      const selection = await captured("selection");
      expect(selection.data).toBe("Open evidence");
      channel.send({ type: "share", enabled: true, document: rendered.document });
      const { reference } = await channel.next("shared", "live browser share");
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
        "frame",
        "route change without repaint",
        (frame) => frame.url === url + "private",
      );
      expect(route.document).not.toBe(rendered.document);
      channel.send({ type: "down", ...point, modifiers: 0, buttons: 1, count: 1 });
      await expect(channel.next("error", "reject stale click")).resolves.toMatchObject({
        code: "stale_document",
        message: expect.stringContaining("page changed"),
      });
      channel.send({ type: "share", enabled: true, document: route.document });
      const fresh = await channel.next("shared", "new route share");
      if (!fresh.reference || fresh.reference === reference) {
        throw new Error("expected a new grant for the current route");
      }
      channel.send({ type: "navigate", url: url + "next" });
      await channel.next(
        "frame",
        "new document",
        (frame) => frame.url === url + "next" && frame.document !== route.document,
      );
      channel.send({
        type: "down",
        ...point,
        modifiers: 0,
        document: route.document,
        buttons: 1,
        count: 1,
      });
      await expect(channel.next("error", "reject previous document")).resolves.toMatchObject({
        code: "stale_document",
        message: expect.stringContaining("page changed"),
      });
      const revoked = await readWithAgent(sessionId, "browser", fresh.reference);
      expect(revoked.problem?.code).toBe("tool_rejected");
      expect(JSON.stringify(revoked)).toContain("no page shared by this name");
      channel.send({ type: "watch", enabled: false });
      channel.send({ type: "navigate", url: url + "unavailable" });
      await expect(channel.next("error", "interrupted navigation")).resolves.toMatchObject({
        code: "navigation_failed",
      });
      channel.send({ type: "watch", enabled: true });
      const failed = await channel.next(
        "frame",
        "failed page on return to the browser",
        (frame) => !!frame.unreachable,
      );
      expect(failed.url).toBe(url + "unavailable");
      channel.send({ type: "navigate", url });
      const recovered = await channel.next(
        "frame",
        "visible page after navigation failure",
        (frame) => frame.url === url,
      );
      expect(recovered.document).not.toBe(failed.document);
      expect(recovered.unreachable).toBeFalsy();
      await expect(channel.leave()).resolves.toMatchObject({ code: 1000, wasClean: true });
    },
    35_000,
  );
});
