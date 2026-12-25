import { VISUAL_CAPABILITIES } from "./agentFixtureFacts";
import { unavailableComponentNotifications } from "@/test/unavailableNotifications";
import { useLocale } from "@/lib/i18n/index";
import type { PluginComponent, WorkbenchContext } from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import { ScrollArea } from "@/ui/index";
import { AgentWorkspaceView } from "@/ui/agent/index";
import { HTTP_HEADERS, PLUGIN_CHUNK } from "@flame/runtime-client/wire";
import { PROTOCOL_VERSION, createFlameClient, createHttpTransport } from "@flame/runtime-client";
import { canonicalJSON, parseJSON, stringifyJSON } from "@frame/sdk/json";
import type { CallPluginRequest } from "@flame/runtime-client/wire";
import { CAPABILITY } from "../../../../plugins/computer/component/methods.generated";
import type {
  HistoryPage,
  OperationRecord,
  Snapshot,
  Surface,
} from "../../../../plugins/computer/component/types";
import { LIMITS } from "../../../../plugins/computer/contracts/limits";
import {
  receiptCapacity,
  type ReceiptEvidence,
} from "../../../../plugins/computer/backend/receiptEvidence";
import { COMPUTER_FIXTURE_VARIANTS, type ComputerFixtureState } from "./computerFixtureStates";
import { COMPUTER_IMAGE_SAMPLES, createComputerFixtureImage } from "./computerFixtureImages";
import { METHODS as COMPUTER_METHODS } from "../../../../plugins/computer/contracts/methods";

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

type Receipt = ReceiptEvidence & {
  readonly kind: "tool" | "command";
  dispatched: boolean;
  outcome?: string;
};

function frame(value: unknown) {
  return `event: rpc\ndata: ${JSON.stringify(value)}\n\n`;
}

async function digestJSON(value: unknown) {
  const hash = await crypto.subtle.digest("SHA-256", encoder.encode(canonicalJSON(value)));
  return [...new Uint8Array(hash)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

async function original(
  id: string,
  kind: Receipt["kind"],
  method: string,
  input: unknown,
  origin: "human" | "model",
  target: CallPluginRequest["target"],
  admittedAt = new Date(Date.now()).toISOString(),
): Promise<Receipt> {
  return {
    id,
    kind,
    method,
    input: canonicalJSON(input),
    inputDigest: await digestJSON(input),
    invocation: canonicalJSON({ id, origin, target }),
    admittedAt,
    dispatched: false,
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

async function recorded(
  id: string,
  code: string,
  result?: unknown,
  admittedAt = minutesAgo(3),
): Promise<Receipt> {
  return {
    ...(await original(id, "tool", "js", engineInput({ code }), "model", target, admittedAt)),
    dispatched: true,
    ...(result !== undefined && { outcome: canonicalJSON({ value: result }) }),
  };
}

async function commanded(
  id: string,
  method: string,
  input: unknown,
  outcome: { value: unknown } | { failure: { code: string; message: string } },
  admittedAt: string,
): Promise<Receipt> {
  return {
    ...(await original(id, "command", method, input, "human", target, admittedAt)),
    dispatched: "value" in outcome,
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
async function scene(state: ComputerFixtureState): Promise<{
  readonly session?: Snapshot["session"];
  readonly receipts: readonly Receipt[];
}> {
  const lease = { openedAt: minutesAgo(4), expiresAt: minutesAgo(-11) };
  const opened = await commanded(
    "recorded-open",
    COMPUTER_METHODS.open,
    { leaseSeconds: 900 },
    { value: { ...control, ...lease, state: "ready" } },
    minutesAgo(4),
  );
  switch (state) {
    case "form":
    case "url": {
      const running = await recorded("recorded-export", EXPORT_CODE, undefined, minutesAgo(1));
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
            requestJSON: JSON.stringify(REQUESTS[state]),
          },
        },
        receipts: [opened, running],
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
        receipts: [
          opened,
          await recorded("recorded-export", EXPORT_CODE, undefined, minutesAgo(1)),
        ],
      };
    case "history": {
      const text = (value: string, isError = false) => ({
        content: [{ type: "text", text: value }],
        ...(isError && { isError }),
      });
      const older = await Promise.all(
        Array.from({ length: 56 }, (_, index) =>
          recorded(
            `recorded-${index}`,
            `await computer.wait(${index + 1});`,
            text(`Waited ${index + 1} ms.`),
            minutesAgo(60 * 26 - index * 20),
          ),
        ),
      );
      return {
        session: { ...control, ...lease, state: "ready" },
        receipts: [
          ...older,
          opened,
          await recorded("recorded-lost", EXPORT_CODE, undefined, minutesAgo(3.5)),
          await recorded(
            "recorded-error",
            EXPORT_CODE,
            text("Error: the menu item “Export…” is disabled\n    at menu (kernel:12:9)", true),
          ),
          await commanded(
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
          await commanded(
            "recorded-refusal",
            COMPUTER_METHODS.execute,
            {
              sessionId: control.id,
              workerId: "worker-before-reset",
              surfaceDigest: digest,
              tool: "js",
              argumentsJSON: JSON.stringify({ code: EXPORT_CODE }),
            },
            {
              failure: {
                code: "worker_replaced",
                message: "read the current computer context before using this worker",
              },
            },
            minutesAgo(1),
          ),
        ],
      };
    }
    default:
      return { receipts: [] };
  }
}

function record(receipt: Receipt): OperationRecord {
  return {
    id: receipt.id,
    kind: receipt.kind,
    method: receipt.method,
    admittedAt: receipt.admittedAt,
    dispatched: receipt.dispatched,
    settled: receipt.outcome !== undefined,
    inputJSON: receipt.input,
    invocationJSON: receipt.invocation,
    ...(receipt.outcome !== undefined ? { outcomeJSON: receipt.outcome } : {}),
  };
}

function commandDecision(entry: Receipt, scope: string) {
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
  if (entry.outcome === undefined)
    return {
      state: "unconfirmed",
      receipt,
      failure: {
        code: "dispatch_unconfirmed",
        recovery: "lookup",
        message: "The original operation is not confirmed.",
      },
    };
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

export async function createComputerConsoleFixture(requestedState: string | null) {
  const state = COMPUTER_FIXTURE_VARIANTS.find(({ id }) => id === requestedState)?.id ?? "default";
  const load = Object.values(modules);
  if (load.length !== 1) throw new Error("computer fixture requires one built component");
  const published = (await load[0]!()) as { Computer: PluginComponent };
  if (typeof published.Computer !== "function")
    throw new Error("computer component export is missing");
  const Computer = published.Computer;
  const owner = new AbortController();
  const subscribers = new Map<ReadableStreamDefaultController<Uint8Array>, number>();
  const { session, receipts } = await scene(state);
  let current: Omit<Snapshot, "receipts"> = {
    host,
    configured: state !== "unconfigured",
    ...(session && { session }),
  };
  const seeded: (Receipt | Promise<Receipt>)[] = [...receipts];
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
  // Retained original evidence is the only receipt owner; capacity, history and
  // results are projected from it.
  const evidence = new Map(
    (await Promise.all(seeded)).map((receipt) => [receipt.id, receipt] as const),
  );

  // An operation of the agent has nobody here who waits for its answer.
  let pending: { key: string; answer?(entry: Receipt): void } | undefined = session?.operation && {
    key: session.operation.id,
  };

  function snapshot(): Snapshot {
    const usage = receiptCapacity(evidence.values(), LIMITS);
    return {
      ...current,
      receipts: state === "full" ? { ...usage, records: LIMITS.maxRecords - 2 } : usage,
    };
  }
  function settle(id: string, outcome: unknown) {
    evidence.get(id)!.outcome = canonicalJSON(outcome);
  }
  function history(input: Record<string, unknown>): HistoryPage {
    const receipts = [...evidence.values()].reverse();
    const start = input.before ? receipts.findIndex(({ id }) => id === input.before) + 1 : 0;
    if (start === 0 && input.before) throw new Error("computer fixture cursor is unknown");
    const page = receipts.slice(start, start + Number(input.limit));
    return {
      entries: page.map((receipt) => {
        const {
          inputJSON: _input,
          invocationJSON: _invocation,
          outcomeJSON: _outcome,
          ...entry
        } = record(receipt);
        return entry;
      }),
      ...(start + page.length < receipts.length ? { next: page.at(-1)!.id } : {}),
    };
  }
  function publish(next: Omit<Snapshot, "receipts">) {
    current = next;
    for (const [subscriber, next] of subscribers) {
      const notification = frame({
        jsonrpc: "2.0",
        method: PLUGIN_CHUNK,
        params: { seq: String(next), data: snapshot() },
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
    [COMPUTER_METHODS.read]: () => snapshot(),
    [COMPUTER_METHODS.context]: () => surface(),
    [COMPUTER_METHODS.history]: (input) => history(input),
    [COMPUTER_METHODS.result]: (input) => {
      const receipt = evidence.get(input.id as string);
      return receipt && record(receipt);
    },
  };
  let interrupted = false;
  const scope = "idp_" + "4".repeat(32);
  const identityHeaders = {
    [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
    [HTTP_HEADERS.scope]: scope,
  };
  const streamResponse = (
    id: string | number,
    { source, operation, target }: CallPluginRequest,
    signal: AbortSignal | null | undefined,
  ) => {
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
  };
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
      const commandResponse = (entry: Receipt) => success(commandDecision(entry, scope));
      if (request.method === "commands.get") {
        const { key } = params as unknown as { key: string };
        const entry = evidence.get(key);
        if (entry?.kind !== "command") return success({ key, state: "absent" });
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
      if (request.method === "plugins.stream")
        return streamResponse(request.id, params, init?.signal);
      if (request.method !== "plugins.call")
        throw new Error("unsupported computer fixture request");
      const method = params.operation;
      const input = params.input as Record<string, unknown>;
      const query = queries[method];
      if (query) return success({ output: query(input) });
      if (!key) throw new Error("fixture command omitted its identity");
      const admitted = await original(key, "command", method, params.input, "human", params.target);
      const previous = evidence.get(key);
      if (previous) return commandResponse(previous);
      evidence.set(key, admitted);
      let result: unknown;
      if (method === COMPUTER_METHODS.open) {
        admitted.dispatched = true;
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
      } else if (method === COMPUTER_METHODS.execute) {
        admitted.dispatched = true;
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
          const refusal = {
            failure: {
              code: "permission_retired",
              message: "the original permission request ended",
            },
          };
          settle(key, refusal);
          publish(current);
          return commandResponse(admitted);
        }
        admitted.dispatched = true;
        const { key: operation, answer } = pending;
        pending = undefined;
        const done = {
          content: [
            { type: "text", text: "Exported 3 pages to export/summary.pdf" },
            { type: "image", mimeType: "image/png", data: capturedImage },
          ],
        };
        const waiting = evidence.get(operation)!;
        settle(operation, {
          value:
            waiting.kind === "tool"
              ? done
              : { commandId: operation, result: done, cleanup: "ended" },
        });
        const { operation: _operation, approval: _approval, ...session } = current.session!;
        publish({ ...current, session: { ...session, state: "ready" } });
        answer?.(waiting);
        result = true;
      } else if (method === COMPUTER_METHODS.close || method === COMPUTER_METHODS.stop) {
        admitted.dispatched = true;
        const {
          operation: _operation,
          approval: _approval,
          surfaceDigest: _surfaceDigest,
          ...session
        } = current.session!;
        publish({ ...current, session: { ...session, state: "closed", reason: "user" } });
        // An interrupted execution keeps its pending original evidence.
        pending?.answer?.(evidence.get(pending.key)!);
        pending = undefined;
        result = current.session;
      } else throw new Error("unsupported computer fixture method");
      settle(key, { value: result });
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
          <ScrollArea>
            <ConsoleFixture Computer={Computer} context={context} />
          </ScrollArea>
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
