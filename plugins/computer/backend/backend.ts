import { receiptDatabase } from "@flame/backend-sdk/sqlite";
import { METHODS } from "../contracts/methods";
import { mkdirSync } from "node:fs";
import { isAbsolute } from "node:path";
import { Backend, Capability, canonicalJSON } from "@flame/backend-sdk";
import { projectNumber } from "@frame/sdk/json";
import { z } from "zod";
import descriptor, {
  schemas,
  type Snapshot,
  type Surface,
} from "../contracts/capability";
import { LIMITS } from "../contracts/limits";
import { configuration } from "./configuration";
import { Control, type ConnectEngine } from "./control";
import { Receipts } from "./receipts";

export function createBackend(
  environment: NodeJS.ProcessEnv = process.env,
  connect?: ConnectEngine,
): Backend {
  const data = environment.PLUGIN_DATA;
  if (!data || !isAbsolute(data))
    throw new Error("computer: absolute plugin data directory is required");
  const config = configuration(environment, data);
  const contract = new Capability(descriptor);
  const backend = new Backend({
    name: "computer",
    toolSummary:
      "Operate desktop apps and browsers in a computer session opened by the user.",
  });
  let control: Control;
  let receipts: Receipts;
  backend.onSetup((context) => {
    mkdirSync(data, { recursive: true, mode: 0o700 });
    receipts = new Receipts(receiptDatabase(environment), LIMITS);
    context.defer(() => receipts.close());
    control = new Control(config, receipts, context.signal, connect);
    context.defer(() => control.close());
  });
  backend.implement(
    contract.portable.method(METHODS.read),
    (value) => schemas.empty.parse(value),
    () => control.snapshot(),
  );
  backend.implementStream<z.infer<typeof schemas.empty>, Snapshot, boolean>(
    contract.portable.method(METHODS.watch),
    (value) => schemas.empty.parse(value),
    (context) => control.watch(context.signal),
  );
  backend.implement(
    contract.portable.method(METHODS.context),
    (value) => schemas.empty.parse(value),
    (): Surface => {
      const { tools, server, ...surface } = control.context();
      return {
        ...surface,
        toolsJSON: canonicalJSON(tools),
        serverJSON: canonicalJSON(server),
      };
    },
  );
  backend.implement(
    contract.portable.method(METHODS.open),
    (value) =>
      schemas.open.parse({
        ...(value as object),
        leaseSeconds: projectNumber(
          (value as { leaseSeconds: unknown }).leaseSeconds,
        ),
      }),
    (context, input) => control.open(context, input.leaseSeconds),
  );
  backend.implement(
    contract.portable.method(METHODS.close),
    (value) => schemas.sessionInput.parse(value),
    (context, input) => control.closeSession(context, input.sessionId),
  );
  backend.implement(
    contract.portable.method(METHODS.stop),
    (value) => schemas.stop.parse(value),
    (context, input) =>
      control.stop(context, input.sessionId, input.operationId),
  );
  backend.implement(
    contract.portable.method(METHODS.execute),
    (value) => schemas.execute.parse(value),
    (context, input) => control.execute(context, input),
  );
  backend.implement(
    contract.portable.method(METHODS.reply),
    (value) => schemas.reply.parse(value),
    (context, input) => control.reply(context, input),
  );
  backend.implement(
    contract.portable.method(METHODS.history),
    (value) =>
      schemas.history.parse({
        ...(value as object),
        limit: projectNumber((value as { limit: unknown }).limit),
      }),
    (_context, input) => control.history(input.before, input.limit),
  );
  backend.implement(
    contract.portable.method(METHODS.result),
    (value) => schemas.resultInput.parse(value),
    (_context, input) => control.result(input.id),
  );
  backend.contribute("computer-control", contract);
  backend.receipts((request) => receipts.receipt(request));
  backend.toolReceipts((request) => receipts.toolReceipt(request));

  backend.tool(
    {
      name: "context",
      title: "Read computer session details",
      description:
        "Read the active computer session, control instructions and available JavaScript APIs.\n\n" +
        "Start here before using computer_js or computer_reset. Read the instructions and the js and js_reset schemas in tools. Copy session_id, worker_id and surface_digest exactly. Refresh this context after a reset, a session or worker change, or loss of the full instructions.\n\n" +
        "Only the user can open a time-limited session in the Computer use view. Check host to identify the computer running Flame. It may differ from the user's chat device.",
      inputSchema: z.toJSONSchema(schemas.empty) as { type: "object" },
      effect: "safe",
    },
    (context) => {
      context.signal.throwIfAborted();
      const surface = control.context();
      const details = {
        session_id: surface.sessionId,
        worker_id: surface.workerId,
        surface_digest: surface.surfaceDigest,
        expires_at: surface.expiresAt,
        instructions: surface.instructions,
        tools: surface.tools,
        host: surface.host,
      };
      return {
        output: {
          details,
          content: [{ kind: "text", text: canonicalJSON(details) }],
        },
      };
    },
  );
  const execute = schemas.execute;
  const identity = {
    session_id: execute.shape.sessionId.describe(
      "The session_id returned by computer_context.",
    ),
    worker_id: execute.shape.workerId.describe(
      "The worker_id returned by computer_context. It changes after computer_reset.",
    ),
    surface_digest: execute.shape.surfaceDigest.describe(
      "The surface_digest returned by computer_context.",
    ),
  };
  for (const { name, tool, title, description, args } of [
    {
      name: "js",
      tool: "js",
      title: "Control the computer",
      description:
        "Use JavaScript to operate desktop apps, interact with a browser or take a screenshot.\n\n" +
        "Read computer_context first. Follow the session instructions and supply the js arguments as an object. Run one call at a time. Variables persist until a reset or the end of the session. Results can include text, screenshots and other media.\n\n" +
        "Actions affect the live computer. Wait for the user to answer any permission request in the Computer use view. If the outcome is unclear, inspect the current state before repeating an action.",
      args: z
        .looseObject({})
        .describe(
          'Arguments matching the js input schema in computer_context, such as `{"code":"..."}`. Keep the original field names.',
        ),
    },
    {
      name: "reset",
      tool: "js_reset",
      title: "Reset the JavaScript worker",
      description:
        "Discard the JavaScript worker's variables and references.\n\n" +
        "Use this when computer_js needs a fresh worker. Resetting leaves actions on the computer in place. Read computer_context again for the new worker_id before continuing.",
      args: z
        .looseObject({})
        .optional()
        .describe(
          "Arguments matching the js_reset input schema in computer_context. Omit when no fields are required.",
        ),
    },
  ] as const) {
    const input = z.strictObject({ ...identity, arguments: args });
    backend.tool(
      {
        name,
        title,
        description,
        inputSchema: z.toJSONSchema(input) as { type: "object" },
      },
      (context, value) => {
        const parsed = value as z.infer<typeof input>;
        return control.tool(context, {
          sessionId: parsed.session_id,
          workerId: parsed.worker_id,
          surfaceDigest: parsed.surface_digest,
          tool,
          arguments: parsed.arguments ?? {},
        });
      },
    );
  }
  return backend;
}
