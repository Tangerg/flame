import { METHODS } from "../contracts/methods";
import { mkdirSync } from "node:fs";
import { isAbsolute, join } from "node:path";
import { toolReceipts } from "@flame/backend-sdk";
import { Backend, Capability, canonicalJSON } from "@flame/backend-sdk/mcp";
import { projectNumber } from "@frame/sdk/json";
import { z } from "zod";
import descriptor, { schemas, type Snapshot } from "../contracts/capability";
import { LIMITS } from "../contracts/limits";
import manifest from "../package/plugin.json";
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
    name: manifest.name,
    version: manifest.version,
    instructions:
      "Control desktop apps and the browser on the computer Flame runs on, after the user opens a control session.",
  });
  let control: Control;
  let receipts: Receipts;
  backend.onSetup((context) => {
    mkdirSync(data, { recursive: true, mode: 0o700 });
    receipts = new Receipts(join(data, "computer.db"), LIMITS);
    context.defer(() => receipts.close());
    control = new Control(config, receipts, context.signal, connect);
    return { close: () => control.close() };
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
    () => control.context(),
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
  backend.receipts((_context, request) => receipts.receipt(request));
  toolReceipts(backend, (_context, request) => receipts.toolReceipt(request));
  backend.bindCapability("control", contract);

  backend.tool(
    {
      name: "context",
      title: "Read computer-control instructions",
      description:
        "Read the instructions and session details that computer_js and computer_reset require.\n\n" +
        "Call this before your first computer_js or computer_reset call and follow the returned instructions; they describe the JavaScript APIs for desktop apps, the browser and screenshots, and the js and js_reset argument schemas. Pass sessionId, workerId and surfaceDigest to those tools exactly as returned here.\n\n" +
        "Read it again after computer_reset, when a call reports that the session or worker changed, or when the full instructions are no longer in the conversation; a summary of them is not enough.\n\n" +
        "The user must first open a time-limited control session in the Computer use view; this tool cannot open one or grant access. The controlled computer is the machine Flame runs on, which may not be the device the user is chatting from.",
      inputSchema: z.toJSONSchema(schemas.empty) as { type: "object" },
      annotations: {
        readOnlyHint: true,
        destructiveHint: false,
        openWorldHint: false,
      },
    },
    (context) => {
      context.signal.throwIfAborted();
      const surface = control.context();
      return {
        structuredContent: surface,
        content: [{ type: "text", text: canonicalJSON(surface) }],
      };
    },
  );
  const execute = schemas.execute.omit({ tool: true });
  const identity = {
    sessionId: execute.shape.sessionId.describe(
      "The sessionId returned by computer_context.",
    ),
    workerId: execute.shape.workerId.describe(
      "The workerId returned by computer_context. It changes after computer_reset.",
    ),
    surfaceDigest: execute.shape.surfaceDigest.describe(
      "The surfaceDigest returned by computer_context.",
    ),
  };
  for (const { name, tool, title, description, argumentsJSON } of [
    {
      name: "js",
      tool: "js",
      title: "Run JavaScript on the controlled computer",
      description:
        "Run JavaScript that operates desktop apps and the browser on the controlled computer.\n\n" +
        'Read computer_context first and follow its instructions; they list the available APIs and the js arguments. Put those arguments in argumentsJSON as one JSON object, such as `{"code": "..."}` plus any title or timeout field the schema declares, and pass sessionId, workerId and surfaceDigest exactly as computer_context returned them.\n\n' +
        "Make one call at a time; a call made while another is running is refused. Variables and references persist between calls until computer_reset or the end of the session. The result contains the script's text output and any screenshots or other media it returns.\n\n" +
        "Actions take real effect on that computer. When an app or site needs permission, the call waits for the user to answer in the Computer use view. If a call ends without a result, its actions may still have happened: check the current state, for example with a screenshot, before repeating them.",
      argumentsJSON:
        'The js arguments as a JSON object string that matches the schema in computer_context, such as `{"code": "..."}`.',
    },
    {
      name: "reset",
      tool: "js_reset",
      title: "Reset the JavaScript worker",
      description:
        "Discard the JavaScript variables and references that computer_js keeps between calls.\n\n" +
        "Use it when that state is broken or no longer needed. It does not undo anything done on the computer, and it is not a way to retry a call that ended without a result.\n\n" +
        "Pass sessionId, workerId and surfaceDigest as computer_context returned them. The workerId changes afterwards, so read computer_context again before the next computer_js call.",
      argumentsJSON:
        "The js_reset arguments as a JSON object string that matches the schema in computer_context; `{}` when it declares none.",
    },
  ] as const) {
    const input = execute.extend({
      ...identity,
      argumentsJSON: execute.shape.argumentsJSON.describe(argumentsJSON),
    });
    backend.tool(
      {
        name,
        title,
        description,
        inputSchema: z.toJSONSchema(input) as { type: "object" },
        annotations: {
          readOnlyHint: false,
          destructiveHint: true,
          idempotentHint: false,
          openWorldHint: true,
        },
      },
      (context, value) =>
        control.tool(context, name, { ...input.parse(value), tool }),
    );
  }
  return backend;
}
