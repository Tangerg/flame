import { VISUAL_CAPABILITIES } from "./agentFixtureFacts";
import { unavailableComponentNotifications } from "@/test/unavailableNotifications";
import { useLocale } from "@/lib/i18n/index";
import type { PluginComponent, WorkbenchContext } from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { AgentWorkspaceView } from "@/ui/agent/index";
import {
  HTTP_HEADERS,
  PLUGINS_STREAM_EVENT,
  type CallPluginRequest,
} from "@flame/runtime-client/wire";
import { PROTOCOL_VERSION, createFlameClient, createHttpTransport } from "@flame/runtime-client";
import { canonicalJSON, parseJSON, stringifyJSON } from "@frame/sdk/json";
import { CAPABILITY } from "../../../../plugins/computer/component/methods.generated";
import type {
  HistoryPage,
  OperationRecord,
  Snapshot,
  Surface,
} from "../../../../plugins/computer/component/types";
import { COMPUTER_FIXTURE_VARIANTS, type ComputerFixtureState } from "./computerFixtureStates";
import { COMPUTER_IMAGE_SAMPLES, createComputerFixtureImage } from "./computerFixtureImages";
import { METHODS as COMPUTER_METHODS } from "../../../../plugins/computer/contracts/methods";
import { MODEL_TOOLS } from "../../../../plugins/computer/contracts/tools";
import { VisualLostReply } from "./visualRefusal";

const modules = import.meta.glob("../../../../plugins/computer/package/**/components/component.js");
const installationId = "55667788-1234-4234-9234-123456789abc";
const digest = "c".repeat(64);
const host = { hostname: "isolated-desktop.example", platform: "linux", arch: "x64" };
const capturedAudio =
  "UklGRkQAAABXQVZFZm10IBAAAAABAAEAQB8AAIA+AAACABAAZGF0YSAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA==";
const encoder = new TextEncoder();

const styles = stylex.create({
  frame: { display: "flex", height: "100dvh", minHeight: 0, minWidth: 0 },
});

function ConsoleFixture({
  Computer,
  context,
}: {
  Computer: PluginComponent;
  context: WorkbenchContext;
}) {
  return <Computer context={context} locale={useLocale()} />;
}

interface Operation {
  readonly id: string;
  readonly method: string;
  readonly input: string;
  readonly invocation: string;
  readonly admittedAt: string;
  outcome?: string;
}

function frame(value: unknown) {
  return `event: rpc\ndata: ${JSON.stringify(value)}\n\n`;
}

function original(
  id: string,
  method: string,
  input: unknown,
  origin: "human" | "model",
  target: CallPluginRequest["target"],
  admittedAt = new Date(Date.now()).toISOString(),
): Operation {
  return {
    id,
    method,
    input: canonicalJSON(input),
    invocation: canonicalJSON({ id, origin, target }),
    admittedAt,
  };
}

const target = { scope: "installation", reference: installationId } as const;
const minutesAgo = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

const control = {
  id: "control-browser-fixture",
  workerId: "worker-browser-fixture",
  surfaceDigest: digest,
};

const engineInput = (args: Record<string, unknown>) => ({
  session_id: control.id,
  worker_id: control.workerId,
  surface_digest: control.surfaceDigest,
  arguments: args,
});

function recorded(
  id: string,
  code: string,
  result?: unknown,
  admittedAt = minutesAgo(3),
): Operation {
  return {
    ...original(id, MODEL_TOOLS.js, engineInput({ code }), "model", target, admittedAt),
    ...(result !== undefined && { outcome: canonicalJSON({ value: result }) }),
  };
}

function commanded(
  id: string,
  method: string,
  input: unknown,
  outcome: { value: unknown } | { failure: { code: string; message: string } },
  admittedAt: string,
): Operation {
  return {
    ...original(id, method, input, "human", target, admittedAt),
    outcome: canonicalJSON(outcome),
  };
}

const EXPORT_CODE = `const editor = await computer.app("com.example.isolated-editor");
await editor.menu("File", "Export…");`;

const REQUESTS = {
  form: {
    mode: "form",
    message: "The example editor asks how to export the document.",
    requestedSchema: {
      type: "object",
      properties: {
        file: {
          type: "string",
          title: "File name",
          description: "Saved in the export folder.",
          minLength: 1,
        },
        format: {
          type: "string",
          title: "Format",
          enum: ["pdf", "png"],
          enumNames: ["PDF document", "PNG images"],
        },
        copies: { type: "integer", title: "Copies", minimum: 1, maximum: 20, default: 1 },
        notify: { type: "boolean", title: "Tell the reviewers" },
        pages: {
          type: "array",
          title: "Pages",
          items: {
            anyOf: [
              { const: "cover", title: "Cover" },
              { const: "summary", title: "Summary" },
              { const: "appendix", title: "Appendix" },
            ],
          },
        },
      },
      required: ["file", "format"],
    },
  },
  url: {
    mode: "url",
    message: "Sign in to the example editor so that the export can go on.",
    url: "https://example.invalid/sign-in?device=isolated-desktop",
    elicitationId: "sign-in-browser-fixture",
  },
};

/** What the control was doing when the scene begins. */
function scene(state: ComputerFixtureState): {
  readonly session?: Snapshot["session"];
  readonly operations: readonly Operation[];
} {
  const lease = { openedAt: minutesAgo(4), expiresAt: minutesAgo(-11) };
  const opened = commanded(
    "recorded-open",
    COMPUTER_METHODS.open,
    { leaseSeconds: 900 },
    { value: { ...control, ...lease, state: "ready" } },
    minutesAgo(4),
  );
  switch (state) {
    case "receipt":
      return { session: { ...control, ...lease, state: "ready" }, operations: [opened] };
    case "answer":
    case "form":
    case "url": {
      const running = recorded("recorded-export", EXPORT_CODE, undefined, minutesAgo(1));
      return {
        session: {
          ...control,
          ...lease,
          state: "executing",
          operation: { id: running.id, tool: "js", startedAt: running.admittedAt },
          approval: {
            id: "permission-browser-fixture",
            sessionId: control.id,
            operationId: running.id,
            requestJSON: JSON.stringify(REQUESTS[state === "answer" ? "form" : state]),
          },
        },
        operations: [opened, running],
      };
    }
    case "stuck":
      return {
        session: {
          id: control.id,
          workerId: control.workerId,
          ...lease,
          state: "faulted",
          reason: "cleanup",
        },
        operations: [opened, recorded("recorded-export", EXPORT_CODE, undefined, minutesAgo(1))],
      };
    case "history": {
      const text = (value: string, isError = false) => ({
        content: [{ type: "text", text: value }],
        ...(isError && { isError }),
      });
      const older = Array.from({ length: 56 }, (_, index) =>
        recorded(
          `recorded-${index}`,
          `await computer.wait(${index + 1});`,
          text(`Waited ${index + 1} ms.`),
          minutesAgo(60 * 26 - index * 20),
        ),
      );
      return {
        session: { ...control, ...lease, state: "ready" },
        operations: [
          ...older,
          commanded(
            "recorded-refusal",
            COMPUTER_METHODS.open,
            { leaseSeconds: 900 },
            {
              failure: {
                code: "engine_unavailable",
                message:
                  "computer: engine connection could not be established (initialize the selected CUA application for this account before opening computer control)",
              },
            },
            minutesAgo(5),
          ),
          opened,
          recorded("recorded-lost", EXPORT_CODE, undefined, minutesAgo(3.5)),
          recorded(
            "recorded-error",
            EXPORT_CODE,
            text("Error: the menu item “Export…” is disabled\n    at menu (kernel:12:9)", true),
          ),
          commanded(
            "recorded-reply",
            COMPUTER_METHODS.reply,
            {
              sessionId: control.id,
              requestId: "recorded-request",
              responseJSON: JSON.stringify({
                action: "accept",
                content: {},
                _meta: { persist: "session" },
              }),
            },
            { value: true },
            minutesAgo(2),
          ),
        ],
      };
    }
    default:
      return { operations: [] };
  }
}

function record({
  id,
  method,
  admittedAt,
  input,
  invocation,
  outcome,
}: Operation): OperationRecord {
  return {
    id,
    method,
    admittedAt,
    inputJSON: input,
    invocationJSON: invocation,
    ...(outcome !== undefined && { outcomeJSON: outcome }),
  };
}

function commandDecision(entry: Operation, scope: string) {
  const receipt = {
    scope,
    key: entry.id,
    method: "plugins.call",
    requestId: entry.id,
    decidedAt: entry.admittedAt,
    refs: [],
    source,
    operation: entry.method,
  };
  if (entry.outcome === undefined) {
    return {
      state: "unconfirmed",
      receipt,
      failure: {
        code: "dispatch_unconfirmed",
        recovery: "lookup",
        message: "The original operation is not confirmed.",
      },
    };
  }
  const outcome = parseJSON(entry.outcome) as
    { value: unknown } | { failure: { code: string; message: string } };
  if ("value" in outcome) return { state: "done", receipt, value: { output: outcome.value } };
  return {
    state: "failed",
    receipt,
    failure: {
      code: "plugin_refused",
      recovery: "review",
      message: outcome.failure.message,
      plugin: { ...outcome.failure, source, operation: entry.method },
    },
  };
}
const source = {
  installationId,
  release: digest,
  contributionId: "computer-control",
  contract: CAPABILITY.reference,
  contractDigest: CAPABILITY.contract,
};

/** Connect the built Computer component to a visual session and its console stream. */
export async function createComputerConsoleFixture(requestedState: string | null) {
  const state = COMPUTER_FIXTURE_VARIANTS.find(({ id }) => id === requestedState)?.id ?? "default";
  const load = Object.values(modules);
  if (load.length !== 1) throw new Error("computer fixture requires one built component");
  const published = (await load[0]!()) as { Computer: PluginComponent };
  if (typeof published.Computer !== "function") {
    throw new Error("computer component export is missing");
  }
  const Computer = published.Computer;
  const owner = new AbortController();
  const subscribers = new Map<ReadableStreamDefaultController<Uint8Array>, number>();
  const { session, operations } = scene(state);
  let current: Snapshot = {
    host,
    configured: state !== "unconfigured",
    ...(session && { session }),
  };
  const seeded = [...operations];
  const capturedImage = createComputerFixtureImage(COMPUTER_IMAGE_SAMPLES[0]);
  if (state === "images") {
    for (const sample of COMPUTER_IMAGE_SAMPLES) {
      seeded.push(
        recorded(sample.id, "recorded capture", {
          content: [
            { type: "image", mimeType: "image/png", data: createComputerFixtureImage(sample) },
          ],
        }),
      );
    }
  } else if (state === "unreadable") {
    for (const [id, data] of [
      ["recorded-unreadable-image", "aW52YWxpZCBQTkc="],
      ["recorded-valid-image", capturedImage],
    ] as const) {
      seeded.push(
        recorded(id, "recorded capture", {
          content: [{ type: "image", mimeType: "image/png", data }],
        }),
      );
    }
  } else if (state === "links") {
    seeded.push(
      recorded("recorded-resource-links", "recorded resource links", {
        content: [
          {
            type: "resource_link",
            title: "",
            name: "Workspace report — 原始说明",
            uri: "https://example.invalid/review/captured-workspace-report-with-retained-source.md",
          },
          {
            type: "resource_link",
            title: " \t ",
            name: " ",
            uri: "https://example.invalid/review/another-captured-file-with-original-identity-and-no-display-title.md",
          },
        ],
      }),
    );
  } else if (state === "unreadable-audio") {
    seeded.push(
      recorded("recorded-unreadable-audio", "recorded audio", {
        content: [
          {
            type: "resource",
            resource: {
              uri: "memory://captures/2026-10-29/review/unreadable-audio-with-retained-source-identity.wav",
              mimeType: "audio/wav",
              blob: "aW52YWxpZCBXQVY=",
            },
          },
          { type: "audio", mimeType: "audio/wav", data: capturedAudio },
        ],
      }),
    );
  } else if (state === "resources") {
    seeded.push(
      recorded("recorded-resources", "recorded resources", {
        content: [
          {
            type: "resource",
            resource: {
              uri: "memory://captures/2026-10-29/review/desktop-window-with-source-context-and-retained-original-identity.png",
              mimeType: "image/png",
              blob: capturedImage,
            },
          },
          {
            type: "resource",
            resource: {
              uri: "memory://captures/2026-10-29/review/audio-stream-with-source-context-and-retained-original-identity.wav",
              mimeType: "audio/wav",
              blob: capturedAudio,
            },
          },
          {
            type: "resource",
            resource: {
              uri: "memory://captures/2026-10-29/review/notes.txt",
              mimeType: "text/plain",
              text: "Captured source remains literal.\n",
            },
          },
        ],
      }),
    );
  }
  // The log in the order of its operations.
  const log = new Map(seeded.map((operation) => [operation.id, operation]));
  const missing = new Map<string, VisualLostReply>();

  // An operation of the agent has nobody here who waits for its answer.
  let pending: { key: string; answer?(entry: Operation): void } | undefined =
    session?.operation && {
      key: session.operation.id,
    };

  function settle(id: string, outcome: unknown) {
    log.get(id)!.outcome = canonicalJSON(outcome);
  }
  function history({ before, limit }: Record<string, unknown>): HistoryPage {
    const end = before === undefined ? log.size : Number(before);
    const start = Math.max(0, end - Number(limit));
    return {
      entries: [...log.values()]
        .slice(start, end)
        .reverse()
        .map(({ id, method, admittedAt, outcome }) => ({
          id,
          method,
          admittedAt,
          settled: outcome !== undefined,
        })),
      ...(start > 0 && { next: String(start).padStart(16, "0") }),
    };
  }
  function publish(next: Snapshot) {
    current = next;
    for (const [subscriber, next] of subscribers) {
      const notification = frame({
        jsonrpc: "2.0",
        method: PLUGINS_STREAM_EVENT,
        params: { chunk: { seq: String(next), data: current } },
      });
      subscriber.enqueue(encoder.encode(notification));
      subscribers.set(subscriber, next + 1);
    }
  }
  function surface(): Surface {
    const session = current.session;
    if (!session) throw new Error("computer fixture has no session");
    return {
      host,
      sessionId: session.id,
      workerId: session.workerId,
      surfaceDigest: session.surfaceDigest!,
      expiresAt: session.expiresAt,
      instructions:
        "This isolated graphical fixture does not control a real desktop. Submit code to inspect its permission and result presentation.",
      toolsJSON:
        '{"tools":[{"name":"js","inputSchema":{"type":"object","properties":{"code":{"type":"string"}},"required":["code"]}},{"name":"js_reset","inputSchema":{"type":"object","properties":{}}}]}',
      serverJSON: '{"name":"computer-browser-fixture","version":"1"}',
    };
  }
  // The recorded owner answers each read from the fixture's current state.
  const queries: Record<string, ((input: Record<string, unknown>) => unknown) | undefined> = {
    [COMPUTER_METHODS.read]: () => current,
    [COMPUTER_METHODS.context]: () => surface(),
    [COMPUTER_METHODS.history]: (input) => history(input),
    [COMPUTER_METHODS.result]: (input) => {
      const operation = log.get(input.id as string);
      return operation && record(operation);
    },
  };
  let interrupted = false;
  const scope = "idp_" + "4".repeat(32);
  const identityHeaders = {
    [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
    [HTTP_HEADERS.scope]: scope,
  };
  function streamResponse(
    id: string | number,
    { source, operation, target }: CallPluginRequest,
    signal: AbortSignal | null | undefined,
  ) {
    let stream: ReadableStreamDefaultController<Uint8Array>;
    const remove = () => {
      if (subscribers.delete(stream)) stream.close();
    };
    if (state === "lost") {
      if (interrupted) throw new TypeError("the fixture connection is down");
      interrupted = true;
      setTimeout(remove, 200);
    }
    return new Response(
      new ReadableStream<Uint8Array>({
        start(controller) {
          stream = controller;
          subscribers.set(controller, 0);
          controller.enqueue(
            encoder.encode(frame({ jsonrpc: "2.0", id, result: { source, operation, target } })),
          );
          publish(current);
          signal?.addEventListener("abort", remove, { once: true });
        },
        cancel() {
          subscribers.delete(stream);
          signal?.removeEventListener("abort", remove);
        },
      }),
      { headers: { ...identityHeaders, "Content-Type": "text/event-stream" } },
    );
  }
  const transport = createHttpTransport({
    baseUrl: "https://computer-fixture.invalid",
    expectedScope: scope,
    fetch: async (_url, init) => {
      const request = JSON.parse(init!.body as string) as {
        id: string | number;
        method: string;
        params: CallPluginRequest & { _command?: { key: string } };
      };
      const params = request.params;
      const key = params._command?.key;
      const success = (result: unknown) =>
        new Response(stringifyJSON({ jsonrpc: "2.0", id: request.id, result }), {
          headers: { ...identityHeaders, "Content-Type": "application/json" },
        });
      const commandResponse = (entry: Operation) => success(commandDecision(entry, scope));
      if (request.method === "commands.get") {
        const { key } = params as unknown as { key: string };
        const entry = log.get(key);
        if (!entry) return success({ key, state: "absent" });
        const lost = missing.get(key);
        if (lost) {
          const status = await lost.beforeResult?.(key);
          if (status) return success(status);
          missing.delete(key);
          publish(current);
        }
        const decision = commandDecision(entry, scope);
        return success({
          key,
          state: "accepted",
          receipt: decision.receipt,
          outcome: decision.state,
          body: { state: "included", refs: [] },
          decision,
        });
      }
      if (request.method === "plugins.stream") {
        return streamResponse(request.id, params, init?.signal);
      }
      if (request.method !== "plugins.call") {
        throw new Error("unsupported computer fixture request");
      }
      const method = params.operation;
      const input = params.input as Record<string, unknown>;
      const query = queries[method];
      if (query) return success({ output: query(input) });
      if (!key) throw new Error("fixture command omitted its identity");
      const previous = log.get(key);
      if (previous) return commandResponse(previous);
      const admitted = original(key, method, params.input, "human", params.target);
      log.set(key, admitted);
      let result: unknown;
      if (method === COMPUTER_METHODS.open) {
        if (state === "receipt") {
          settle(key, { failure: { code: "engine_unavailable", message: "Engine offline" } });
          publish(current);
          return commandResponse(admitted);
        }
        publish({
          host,
          configured: true,
          session: {
            ...control,
            state: "ready",
            openedAt: new Date(Date.now()).toISOString(),
            expiresAt: new Date(Date.now() + Number(input.leaseSeconds) * 1000).toISOString(),
          },
        });
        result = current.session;
      } else if (method === COMPUTER_METHODS.execute && state === "receipt") {
        result = {
          commandId: key,
          result: { content: [{ type: "text", text: "Recorded result" }] },
          cleanup: "ended",
        };
      } else if (method === COMPUTER_METHODS.execute) {
        publish({
          ...current,
          session: {
            ...current.session!,
            state: "executing",
            operation: { id: key, tool: "js", startedAt: new Date(Date.now()).toISOString() },
            approval: {
              id: "permission-browser-fixture",
              operationId: key,
              sessionId: current.session!.id,
              requestJSON: JSON.stringify({
                mode: "form",
                message: "Allow control of the isolated example editor?",
                requestedSchema: { type: "object", properties: {} },
                _meta: {
                  codex_approval_kind: "mcp_tool_call",
                  connector_id: "computer-use",
                  tool_params: { app: "com.example.isolated-editor" },
                  persist: ["session"],
                  riskLevel: "high",
                  warningSubtitle: "The editor can write files on the isolated Runtime host.",
                },
              }),
            },
          },
        });
        return await new Promise<Response>((resolve, reject) => {
          pending = { key, answer: (entry) => resolve(commandResponse(entry)) };
          init?.signal?.addEventListener("abort", () => reject(init.signal!.reason), {
            once: true,
          });
        });
      } else if (method === COMPUTER_METHODS.reply) {
        if (!pending || input.requestId !== current.session?.approval?.id) {
          // A refused command did nothing, so the log does not hold it.
          log.delete(key);
          return commandResponse({
            ...admitted,
            outcome: canonicalJSON({
              failure: {
                code: "permission_retired",
                message: "the original permission request ended",
              },
            }),
          });
        }
        const { key: operation, answer } = pending;
        pending = undefined;
        const response = parseJSON(String(input.responseJSON)) as { action: string };
        const done =
          response.action === "decline"
            ? { content: [{ type: "text", text: "The request was declined." }] }
            : {
                content: [
                  { type: "text", text: "Exported 3 pages to export/summary.pdf" },
                  { type: "image", mimeType: "image/png", data: capturedImage },
                ],
              };
        const waiting = log.get(operation)!;
        settle(operation, {
          value:
            waiting.method === MODEL_TOOLS.js
              ? done
              : { commandId: operation, result: done, cleanup: "ended" },
        });
        const { operation: _operation, approval: _approval, ...session } = current.session!;
        current = { ...current, session: { ...session, state: "ready" } };
        answer?.(waiting);
        result = true;
      } else if (method === COMPUTER_METHODS.close || method === COMPUTER_METHODS.stop) {
        const {
          operation: _operation,
          approval: _approval,
          surfaceDigest: _surfaceDigest,
          ...session
        } = current.session!;
        publish({ ...current, session: { ...session, state: "closed", reason: "user" } });
        // The log keeps an interrupted operation without an outcome.
        pending?.answer?.(log.get(pending.key)!);
        pending = undefined;
        result = current.session;
      } else {
        throw new Error("unsupported computer fixture method");
      }
      settle(key, { value: result });
      if (
        (state === "receipt" && method === COMPUTER_METHODS.execute) ||
        (state === "answer" && method === COMPUTER_METHODS.reply)
      ) {
        const lost = VisualLostReply.checking({ output: result });
        missing.set(key, lost);
        throw lost;
      }
      publish(current);
      if (state === "lost") throw new TypeError("the fixture connection is down");
      return commandResponse(admitted);
    },
  });
  const journal = new Map<string, unknown>();
  const client = createFlameClient(transport, {
    mutationStorage: {
      get: (key) => structuredClone(journal.get(key)),
      set: (key, value) => {
        journal.set(key, structuredClone(value));
      },
      remove: (key) => {
        journal.delete(key);
      },
      keys: () => [...journal.keys()],
    },
    capabilities: () => ({ ...VISUAL_CAPABILITIES, features: ["plugins"], scope }),
  });
  const context: WorkbenchContext = {
    component: { installationId, release: digest, componentId: "computer" },
    binding: source,
    signal: owner.signal,
    runtime: client,
    runtimeIdentity: client,
    telemetry: { read: () => ({ spans: [], logs: [], metrics: [] }), clear: () => undefined },
    track: (operation) => operation(owner.signal),
    saveFile: async () => "requested",
    notifications: unavailableComponentNotifications,
    subscribeRootRunSettlements() {
      throw new Error("This fixture must not observe run settlements");
    },
    registerCommand() {
      throw new Error("This fixture must not register client commands");
    },
    registerComposerSlashHint() {
      throw new Error("This fixture must not register composer hints");
    },
    registerTextSelectionAction() {
      throw new Error("This fixture must not register text selection actions");
    },
    compose: () => {
      throw new Error("computer fixture has no composition");
    },
  };
  return {
    node: (
      <div {...stylex.props(styles.frame)}>
        <AgentWorkspaceView>
          <div {...stylex.props(vocab.scroller)}>
            <ConsoleFixture Computer={Computer} context={context} />
          </div>
        </AgentWorkspaceView>
      </div>
    ),
    client,
    close: async () => {
      owner.abort();
      await client.close();
    },
  };
}
