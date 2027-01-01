import type { Readable, Writable } from "node:stream";
import { Refusal, validName, type Awaitable, type Lifetime } from "@frame/sdk";
import { freezeJSON } from "@frame/sdk/json";
import {
  Capability as PortableCapability,
  collection,
  compileSchema,
  identifyJSON,
  serve,
  type CallContext as FrameCallContext,
  type Client,
  type Handlers,
  type Invocation as FrameInvocation,
  type Provider,
} from "@frame/sdk/node";
import type { Capability, Method } from "./contract.ts";
import { reportFailure } from "./diagnostic.ts";
import { decodeReply, type RetainedCommand } from "./reply.ts";
import type {
  CallOutputCitation,
  CallOutputMedia,
  MethodInputs,
  MethodOutputs,
} from "./tools.generated.ts";
import wire from "./protocol.generated.json";

export type { BackendHandlers, Provider };

/**
 * Runtime's closed vocabulary for who started a call, mirroring the Go SDK's
 * extension.Human, Model and Automatic.
 */
export const InvocationOrigin = {
  Human: "human",
  Model: "model",
  Automatic: "automatic",
} as const;

export interface Invocation extends FrameInvocation {
  readonly origin: (typeof InvocationOrigin)[keyof typeof InvocationOrigin];
}

const invocationOrigins: ReadonlySet<string> = new Set(
  Object.values(InvocationOrigin),
);

// Runtime relays only its own origins, so any other is not a Flame call.
function flameInvocation(invocation: FrameInvocation): Invocation {
  if (!invocationOrigins.has(invocation.origin)) {
    throw new Error("plugin: unknown invocation origin");
  }
  return invocation as Invocation;
}

export const InvocationScope = {
  Call: "call",
  Installation: "installation",
} as const;

function capabilities(descriptors: Record<string, string>) {
  return new Map(
    Object.entries(descriptors).map(
      ([slot, descriptor]) =>
        [slot, new PortableCapability(descriptor)] as const,
    ),
  );
}

const fixedImports = capabilities(wire.imports);
const fixedExports = capabilities(wire.exports);

export type RuntimeClient = Client<PortableCapability>;

function runtimeClient(
  imports: Readonly<Record<string, readonly Provider<PortableCapability>[]>>,
): RuntimeClient | undefined {
  const hosts = imports[wire.constants.hostImport]!;
  if (hosts.length > 1) throw new Error("plugin: multiple backend hosts");
  const host = hosts[0]?.source;
  const runtime = {};
  for (const [slot] of fixedImports) {
    if (slot === wire.constants.hostImport) continue;
    const grants = imports[slot]!;
    const source = grants[0]?.source;
    if (
      grants.length !== hosts.length ||
      source?.installationId !== host?.installationId ||
      source?.release !== host?.release ||
      source?.unitId !== host?.unitId
    ) {
      throw new Error("plugin: runtime imports must share the backend host");
    }
    if (grants[0]) Object.assign(runtime, grants[0].client);
  }
  return host && Object.freeze(runtime);
}

type ReadonlyWire<T> = T extends object
  ? { readonly [K in keyof T]: ReadonlyWire<T[K]> }
  : T;

/** Where the Run that calls a model Tool works. */
export type Execution = ReadonlyWire<MethodInputs["call"]["execution"]>;

export interface CallContext {
  readonly signal: AbortSignal;
  readonly command?: CommandEvidence;
  /** Relay it on every import call made for the same work. */
  readonly invocation?: Invocation;
  readonly execution?: Execution;
}

export interface CommandEvidence extends ReceiptRequest {
  readonly input: string;
  /** Captures the wire value a store can commit with this command. */
  readonly captureResult: Method["admitOutput"];
}

export type ReceiptRequest = ReadonlyWire<MethodInputs["receipt"]>;

// Frame admits these values against the same descriptors that produce the types.
function receiptRequest(input: unknown): ReceiptRequest {
  const request = input as ReceiptRequest;
  if (!validName(request.method)) {
    throw new Error("plugin: invalid receipt method");
  }
  return request;
}

/** Keeps how the commands of a backend ended. */
export interface ReceiptStore {
  /** Returns undefined for a command the backend never admitted. */
  read(request: ReceiptRequest): Awaitable<RetainedCommand | undefined>;
  /**
   * Keeps the refusal of a command unless the store already knows the command.
   */
  refuse(command: ReceiptRequest, refusal: Refusal): Awaitable<void>;
}

const neverAdmitted: RetainedCommand = {
  reply: {
    failure: {
      code: wire.constants.failedCode,
      message: "the command ended before it took effect",
    },
  },
};

// The end of an admitted command that no longer runs and left no reply.
const interrupted = {
  unconfirmed: {
    message: "the command was interrupted and may have taken effect",
  },
};

export type ToolResult = ReadonlyWire<MethodOutputs["call"]>;
export type ToolOutput = ToolResult["output"];
export type ToolBlock = NonNullable<ToolOutput["content"]>[number];
export type ToolCitation = ReadonlyWire<CallOutputCitation>;
export type ToolMedia = ReadonlyWire<CallOutputMedia>;

type ToolReceipt = ReadonlyWire<MethodOutputs["receipt"]>;

/**
 * A JSON Schema whose instances are objects, as Scope requires of Tool input.
 */
export interface ObjectSchema {
  readonly type: "object";
  readonly [keyword: string]: unknown;
}

export interface ToolDescriptor {
  readonly name: string;
  readonly title: string;
  readonly description: string;
  readonly inputSchema: ObjectSchema;
  readonly outputSchema?: ObjectSchema;
}

type ToolQuery = (
  context: CallContext,
  input: unknown,
) => Awaitable<ToolResult>;

/**
 * A receipt retains the command's value. The model reads the result of that
 * value, whether the call answered or its answer was lost.
 */
export interface ToolCommand<R> {
  execute(context: CallContext, input: unknown): Awaitable<R>;
  result(value: R): Awaitable<ToolResult>;
}

export type StreamFrame<C, R> =
  { kind: "chunk"; value: C } | { kind: "result"; value: R };

export interface SetupContext {
  readonly lifetime: Lifetime;
  /** Absent when the package is isolated. */
  readonly runtime: RuntimeClient | undefined;
  /** The providers Runtime planned for each slot `requires` returned. */
  readonly requirements: Readonly<
    Record<string, readonly Provider<PortableCapability>[]>
  >;
}

type Decoder<P> = (value: unknown) => P;

type Setup = (
  context: SetupContext,
  handlers: BackendHandlers,
) => Awaitable<ReceiptStore | void>;

interface Bound {
  readonly method: Method;
  invoke(input: unknown, frame: FrameCallContext<unknown>): Promise<unknown>;
}

interface ToolContract {
  readonly name: string;
  readonly definition: unknown;
  readonly admitInput: (value: unknown) => unknown;
  readonly admitOutput?: (value: unknown) => unknown;
}

interface QueryTool extends ToolContract {
  readonly query: ToolQuery;
}

interface CommandTool extends ToolContract {
  readonly command: ToolCommand<unknown>;
}

type BoundTool = QueryTool | CommandTool;

export function requirementSlot(
  contribution: string,
  requirement: string,
): string {
  return contribution + "/" + requirement;
}

// A Tool retains the value before its result function projects it for the model.
const captureToolValue = compileSchema({});

function callContext(
  { signal, invocation }: FrameCallContext<unknown>,
  command?: CommandEvidence,
  execution?: Execution,
): CallContext {
  return Object.freeze({
    signal,
    invocation: invocation && flameInvocation(invocation),
    command,
    execution,
  });
}

function commandEvidence(
  id: string,
  method: string,
  input: unknown,
  captureResult: Method["admitOutput"],
): CommandEvidence {
  const { canonical, digest } = identifyJSON(input);
  return Object.freeze({
    id,
    method,
    input: canonical,
    inputDigest: digest,
    captureResult,
  });
}

export function originalCommand(context: CallContext): CommandEvidence {
  if (!context.command) {
    throw new Error("plugin: a query has no command identity");
  }
  return context.command;
}

function toolFailure(
  failureKind: NonNullable<ToolResult["failureKind"]>,
  text: string,
): ToolResult {
  return { output: { content: [{ kind: "text", text }] }, failureKind };
}

function refusedTool({ code, message }: Refusal): ToolResult {
  return code === wire.constants.failedCode
    ? toolFailure("failed", message)
    : toolFailure("rejected", code + ": " + message);
}

// A host that gives up a start closes the connection without a request, so an
// answer can find no reader. That ends the backend like the end of its input.
function endedByHost(cause: unknown): void {
  if (!(cause instanceof Error && "code" in cause && cause.code === "EPIPE")) {
    throw cause;
  }
}

async function admitResult(
  { admitOutput }: ToolContract,
  produced: Awaitable<ToolResult>,
): Promise<ToolResult> {
  const result = await produced;
  if (result.failureKind === undefined) admitOutput?.(result.output.details);
  return result;
}

// An error that passes through here to Frame leaves the outcome unknown, which
// ends the whole Run tree as lost.
async function commandResult(
  tool: CommandTool,
  end: () => Awaitable<unknown>,
): Promise<ToolResult> {
  let value: unknown;
  try {
    value = await end();
  } catch (cause) {
    if (cause instanceof Refusal) return refusedTool(cause);
    throw cause;
  }
  try {
    return await admitResult(tool, tool.command.result(value));
  } catch (cause) {
    reportFailure(`tool "${tool.name}" returned an unreadable result`, cause);
    return toolFailure(
      "failed",
      `tool "${tool.name}" took effect, but its result is unreadable`,
    );
  }
}

/**
 * A backend is the one Frame unit of its plugin. Besides its contributions it
 * imports the Runtime and host services and exports its receipts and Tools,
 * the same unit the Go SDK serves.
 */
export class Backend {
  readonly #toolSummary: string | undefined;
  readonly #contributions = new Map<string, Capability>();
  readonly #requirements = new Map<string, Capability>();
  #setup?: Setup;
  #served = false;

  /** The summary is the first thing a model reads about the Tools. */
  constructor({ toolSummary }: { toolSummary?: string } = {}) {
    this.#toolSummary = toolSummary;
  }

  #assertOpen(): void {
    if (this.#served) throw new Error("plugin: backend declaration is frozen");
  }

  contribute(id: string, contract: Capability): void {
    this.#assertOpen();
    if (!validName(id) || fixedExports.has(id) || this.#contributions.has(id)) {
      throw new Error("plugin: invalid or duplicate contribution");
    }
    this.#contributions.set(id, contract);
  }

  requires(contribution: string, requirement: string, contract: Capability) {
    this.#assertOpen();
    const slot = requirementSlot(contribution, requirement);
    if (
      !this.#contributions.has(contribution) ||
      !validName(requirement) ||
      this.#requirements.has(slot)
    ) {
      throw new Error("plugin: invalid or duplicate requirement");
    }
    this.#requirements.set(slot, contract);
    return slot;
  }

  /**
   * Bind handlers after the Host has supplied the imports. The returned
   * store answers for both contribution commands and command Tools.
   */
  onSetup(handler: Setup): void {
    this.#assertOpen();
    if (this.#setup) throw new Error("plugin: setup is already registered");
    this.#setup = handler;
  }

  serve(options: { input?: Readable; output?: Writable } = {}): Promise<void> {
    this.#assertOpen();
    this.#served = true;
    type Slot = ReturnType<typeof collection<PortableCapability>>;
    const imports: Record<string, Slot> = {};
    for (const [slot, contract] of fixedImports) {
      imports[slot] = collection(contract);
    }
    for (const [slot, contract] of this.#requirements) {
      imports[slot] = collection(contract.portable);
    }
    const exports = Object.fromEntries(fixedExports);
    for (const [id, contract] of this.#contributions) {
      exports[id] = contract.portable;
    }
    return serve(
      {
        id: wire.constants.unitId,
        imports,
        exports,
        setup: async ({ imports: bound, lifetime }) => {
          const runtime = runtimeClient(bound);
          const requirements = Object.fromEntries(
            [...this.#requirements.keys()].map(
              (slot) => [slot, bound[slot]!] as const,
            ),
          );
          const context: SetupContext = Object.freeze({
            lifetime,
            runtime,
            requirements: Object.freeze(requirements),
          });
          return BackendHandlers.prepare(
            context,
            this.#setup,
            this.#contributions,
            this.#toolSummary,
          );
        },
      },
      { ...options, log: reportFailure },
    ).catch(endedByHost);
  }
}

// The Host plans imports from the declaration. Each activation binds its
// handlers and receipts to the resources opened under its own lifetime.
class BackendHandlers {
  readonly #methods = new Map<string, Bound>();
  readonly #tools = new Map<string, BoundTool>();
  // Frame answers a canceled caller before the command has ended, so a call
  // and a receipt of one command take turns.
  readonly #turns = new Map<string, Promise<void>>();
  #receipts?: ReceiptStore;
  #ready = false;

  static async prepare(
    context: SetupContext,
    setup: Setup | undefined,
    contributions: ReadonlyMap<string, Capability>,
    toolSummary: string | undefined,
  ) {
    const handlers = new BackendHandlers();
    handlers.#receipts = (await setup?.(context, handlers)) ?? undefined;
    handlers.#ready = true;
    const exports: Record<string, Handlers<PortableCapability>> = {
      [wire.constants.receiptsExport]: handlers.#receiptHandlers(),
      [wire.constants.toolsExport]: handlers.#toolHandlers(toolSummary),
    };
    for (const [id, contract] of contributions) {
      exports[id] = handlers.#implement(contract);
    }
    return exports;
  }

  #assertOpen(): void {
    if (this.#ready) throw new Error("plugin: backend setup has ended");
  }

  #register<P>(
    method: Method,
    decode: Decoder<P>,
    run: (
      context: CallContext,
      input: P,
      frame: FrameCallContext<unknown>,
    ) => Awaitable<unknown>,
  ): void {
    this.#assertOpen();
    const { name } = method.descriptor;
    if (this.#methods.has(name)) {
      throw new Error("plugin: duplicate method implementation");
    }
    this.#methods.set(name, {
      method,
      invoke: async (input, frame) => {
        const command =
          frame.commandID === undefined
            ? undefined
            : commandEvidence(frame.commandID, name, input, method.admitOutput);
        const context = callContext(frame, command);
        const call = () => run(context, decode(input), frame);
        if (command) return this.#command(context, call);
        context.signal.throwIfAborted();
        return call();
      },
    });
  }

  implement<P, R>(
    method: Method,
    decode: Decoder<P>,
    handler: (context: CallContext, input: P) => Awaitable<R>,
  ): void {
    if (method.admitChunk) {
      throw new Error("plugin: a streaming method needs implementStream");
    }
    this.#register(method, decode, (context, input) => handler(context, input));
  }

  implementStream<P, C, R>(
    method: Method,
    decode: Decoder<P>,
    handler: (
      context: CallContext,
      input: P,
    ) => AsyncIterable<StreamFrame<C, R>>,
  ): void {
    if (!method.admitChunk) {
      throw new Error("plugin: a unary method needs implement");
    }
    this.#register(method, decode, (context, input, frame) =>
      this.#stream(handler(context, input), frame),
    );
  }

  // A query changes nothing, so an error of it is a failure the model reads.
  queryTool(descriptor: ToolDescriptor, query: ToolQuery): void {
    this.#tool(descriptor, { query });
  }

  // A command leaves a receipt, the only evidence of what an interrupted call
  // did.
  commandTool<R>(descriptor: ToolDescriptor, command: ToolCommand<R>): void {
    this.#tool(descriptor, { command });
  }

  #tool(
    descriptor: ToolDescriptor,
    served: Pick<QueryTool, "query"> | Pick<CommandTool, "command">,
  ): void {
    this.#assertOpen();
    const { name, title, description, inputSchema, outputSchema } = descriptor;
    if (
      !validName(name) ||
      this.#tools.has(name) ||
      typeof title !== "string" ||
      !title.trim() ||
      typeof description !== "string" ||
      !description.trim()
    ) {
      throw new Error("plugin: invalid or duplicate tool");
    }
    const input = freezeJSON(inputSchema);
    const output = freezeJSON(outputSchema);
    this.#tools.set(name, {
      name,
      definition: {
        name,
        title,
        description,
        ...("query" in served ? { effect: "safe" } : {}),
        input_schema: input,
        ...(output === undefined ? {} : { output_schema: output }),
      },
      admitInput: compileSchema(input),
      admitOutput: output === undefined ? undefined : compileSchema(output),
      ...served,
    });
  }

  #implement(contract: Capability) {
    const handlers: Record<
      string,
      (input: unknown, frame: FrameCallContext<unknown>) => Promise<unknown>
    > = {};
    for (const { name } of contract.portable.descriptor.methods) {
      const bound = this.#methods.get(name);
      if (bound?.method.identity !== contract.portable.method(name).identity) {
        throw new Error(`plugin: contribution method ${name} is unimplemented`);
      }
      handlers[name] = bound.invoke;
    }
    return contract.portable.implement(handlers);
  }

  // Runs one command. After an error, what the backend retained decides how it
  // ended, so that the caller is told the same as everyone who reads the receipt.
  #command(
    context: CallContext,
    run: () => Awaitable<unknown>,
  ): Promise<unknown> {
    const { id, method, inputDigest } = originalCommand(context);
    const command = { id, method, inputDigest };
    return this.#inTurn(id, async () => {
      // A receipt read before the command began has already answered that it
      // never took effect.
      context.signal.throwIfAborted();
      try {
        return await run();
      } catch (cause) {
        if (cause instanceof Refusal) {
          await this.#receipts?.refuse(command, cause);
        }
        const retained = await this.#retained(command);
        // The store knows another command under this identity.
        if (!retained && cause instanceof Refusal) throw cause;
        const { reply } = retained ?? neverAdmitted;
        if (!reply) throw cause;
        const answered =
          cause instanceof Refusal &&
          "failure" in reply &&
          reply.failure.code === cause.code;
        if (!answered && !context.signal.aborted) {
          reportFailure(`command "${method}" failed`, cause);
        }
        return decodeReply(reply);
      }
    });
  }

  async #inTurn<T>(id: string, use: () => Promise<T>): Promise<T> {
    for (let last; (last = this.#turns.get(id));) {
      await last;
    }
    const { promise, resolve } = Promise.withResolvers<void>();
    this.#turns.set(id, promise);
    try {
      return await use();
    } finally {
      this.#turns.delete(id);
      resolve();
    }
  }

  async #retained(
    request: ReceiptRequest,
  ): Promise<RetainedCommand | undefined> {
    return this.#receipts ? this.#receipts.read(request) : {};
  }

  // A caller asks for a receipt after its call returned. Frame has then aborted
  // a call that still waits for its turn, so that call cannot take effect.
  #receipt(value: unknown): Promise<RetainedCommand> {
    const request = receiptRequest(value);
    return this.#inTurn(
      request.id,
      async () => (await this.#retained(request)) ?? neverAdmitted,
    );
  }

  async #stream(
    parts: AsyncIterable<StreamFrame<unknown, unknown>>,
    frame: FrameCallContext<unknown>,
  ): Promise<unknown> {
    let final: { value: unknown } | undefined;
    for await (const part of parts) {
      if (final) {
        throw new Error("plugin: stream continued after its final result");
      }
      if (part.kind === "result") {
        final = { value: part.value };
      } else {
        await frame.emit(part.value);
      }
    }
    if (!final) throw new Error("plugin: stream ended without its result");
    return final.value;
  }

  async #callTool(
    input: unknown,
    frame: FrameCallContext<unknown, "command">,
  ): Promise<ToolResult> {
    const call = input as MethodInputs["call"];
    const tool = this.#tools.get(call.name);
    if (!tool) throw new Refusal("unknown_tool", "plugin: unknown tool");
    let admitted: unknown;
    try {
      admitted = tool.admitInput(call.arguments);
    } catch (cause) {
      return toolFailure(
        "rejected",
        cause instanceof Error ? cause.message : "invalid Tool arguments",
      );
    }
    if ("command" in tool) {
      const command = commandEvidence(
        frame.commandID,
        call.name,
        admitted,
        captureToolValue,
      );
      const context = callContext(frame, command, call.execution);
      return commandResult(tool, () =>
        this.#command(context, () => tool.command.execute(context, admitted)),
      );
    }
    const context = callContext(frame, undefined, call.execution);
    try {
      return await admitResult(tool, tool.query(context, admitted));
    } catch (cause) {
      if (cause instanceof Refusal) return refusedTool(cause);
      if (!context.signal.aborted) {
        reportFailure(`tool "${tool.name}" failed`, cause);
      }
      return toolFailure("failed", `tool "${tool.name}" failed`);
    }
  }

  // An absent result leaves the outcome of the call unknown.
  async #toolReceipt(value: unknown): Promise<ToolReceipt> {
    const { method } = receiptRequest(value);
    const tool = this.#tools.get(method);
    if (!tool || !("command" in tool)) return {};
    const { reply } = await this.#receipt(value);
    if (!reply) return {};
    return { result: await commandResult(tool, () => decodeReply(reply)) };
  }

  #toolHandlers(toolSummary: string | undefined) {
    const tools = [...this.#tools.values()];
    if (!this.#receipts && tools.some((tool) => "command" in tool)) {
      throw new Error("plugin: command tools require receipts");
    }
    const catalog = freezeJSON({
      ...(toolSummary === undefined ? {} : { summary: toolSummary }),
      tools: tools.map((tool) => tool.definition),
    });
    return fixedExports.get(wire.constants.toolsExport)!.implement({
      list: () => catalog,
      call: (input, frame) => this.#callTool(input, frame),
      receipt: (request) => this.#toolReceipt(request),
    });
  }

  #receiptHandlers() {
    return fixedExports.get(wire.constants.receiptsExport)!.implement({
      get: async (request) => {
        const { reply } = await this.#receipt(request);
        return { reply: reply ?? interrupted };
      },
    });
  }
}
