import type { Readable, Writable } from "node:stream";
import {
  Lifetime,
  Refusal,
  validName,
  type Awaitable,
  type Cleanup,
  type Release,
} from "@frame/sdk";
import { freezeJSON } from "@frame/sdk/json";
import {
  Capability as PortableCapability,
  admitCallerInvocation,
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
import { failureDiagnostic } from "./diagnostic.ts";
import { decodeReply, type RetainedCommand } from "./reply.ts";
import type {
  CallOutputCitation,
  CallOutputMedia,
  MethodInputs,
  MethodOutputs,
} from "./tools.generated.ts";
import wire from "./protocol.generated.json";

export type { Provider };

// Runtime's closed vocabulary for who started a call, mirroring the Go SDK's
// extension.Human, Model and Automatic.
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
  if (!invocationOrigins.has(invocation.origin))
    throw new Error("plugin: unknown invocation origin");
  return invocation as Invocation;
}

export function admitInvocation(value: unknown): Invocation {
  return flameInvocation(admitCallerInvocation(value));
}

export const InvocationScope = {
  Call: "call",
  Installation: "installation",
} as const;

const fixedImports = Object.entries(wire.imports).map(
  ([slot, descriptor]) => [slot, new PortableCapability(descriptor)] as const,
);
const receiptsContract = new PortableCapability(wire.exports.receipts);
const toolsContract = new PortableCapability(wire.exports.tools);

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
    )
      throw new Error("plugin: runtime imports must share the backend host");
    if (grants[0]) Object.assign(runtime, grants[0].client);
  }
  return host && Object.freeze(runtime);
}

type ReadonlyWire<T> = T extends object
  ? { readonly [K in keyof T]: ReadonlyWire<T[K]> }
  : T;

// The calling Run's scope on a model Tool call.
export type ToolContext = ReadonlyWire<MethodInputs["call"]["context"]>;

export interface CallContext {
  readonly signal: AbortSignal;
  readonly command?: CommandEvidence;
  // Relay it on every import call made for the same work.
  readonly invocation?: Invocation;
  readonly toolContext?: ToolContext;
}

export interface CommandEvidence extends ReceiptRequest {
  readonly kind: "command" | "tool";
  readonly input: string;
}

export type ReceiptRequest = ReadonlyWire<MethodInputs["receipt"]>;

// Frame admits these values against the same descriptors that produce the types.
function receiptRequest(input: unknown): ReceiptRequest {
  const request = input as ReceiptRequest;
  if (!validName(request.method))
    throw new Error("plugin: invalid receipt method");
  return request;
}

// Returns undefined for a command the backend never admitted.
type ReceiptReader = (
  request: ReceiptRequest,
) => Awaitable<RetainedCommand | undefined>;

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

// A JSON Schema whose instances are objects, as Scope requires of Tool input.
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

// A receipt retains the command's value. The model reads the result of that
// value, whether the call answered or its answer was lost.
export interface ToolCommand<R> {
  execute(context: CallContext, input: unknown): Awaitable<R>;
  result(value: R): Awaitable<ToolResult>;
}

export type StreamFrame<C, R> =
  { kind: "chunk"; value: C } | { kind: "result"; value: R };

export interface SetupContext {
  readonly signal: AbortSignal;
  readonly lifetime: Lifetime;
  // Absent when the package is isolated.
  readonly runtime: RuntimeClient | undefined;
  // The providers Runtime planned for each slot `requires` returned.
  readonly requirements: Readonly<
    Record<string, readonly Provider<PortableCapability>[]>
  >;
  defer(cleanup: () => Awaitable<void | Release>): Cleanup;
}

type Decoder<P> = (value: unknown) => P;

interface Bound {
  readonly method: Method;
  readonly decode: Decoder<unknown>;
  readonly handler?: (context: CallContext, input: unknown) => unknown;
  readonly stream?: (
    context: CallContext,
    input: unknown,
  ) => AsyncIterable<StreamFrame<unknown, unknown>>;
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

function callContext(
  frame: FrameCallContext<unknown>,
  method: string,
  input: unknown,
  toolContext?: ToolContext,
): CallContext {
  const { signal, commandID: id } = frame;
  const invocation = frame.invocation && flameInvocation(frame.invocation);
  if (id === undefined) return Object.freeze({ signal, invocation });
  const { canonical, digest } = identifyJSON(input);
  const command: CommandEvidence = Object.freeze({
    id,
    kind: toolContext ? "tool" : "command",
    method,
    input: canonical,
    inputDigest: digest,
  });
  return Object.freeze({ signal, invocation, command, toolContext });
}

export function originalCommand(context: CallContext): CommandEvidence {
  if (!context.command)
    throw new Error("plugin: a query has no command identity");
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

// Only a refusal's message is public. The log names the category and location
// of an error the caller cannot read.
function report(summary: string, cause: unknown): void {
  process.stderr.write(failureDiagnostic(summary, cause));
}

// A host that gives up a start closes the connection without a request, so an
// answer can find no reader. That ends the backend like the end of its input.
function endedByHost(cause: unknown): void {
  if (!(cause instanceof Error && "code" in cause && cause.code === "EPIPE"))
    throw cause;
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
    report(`tool "${tool.name}" returned an unreadable result`, cause);
    return toolFailure(
      "failed",
      `tool "${tool.name}" took effect, but its result is unreadable`,
    );
  }
}

// A backend is the one Frame unit of its plugin. Besides its contributions it
// imports the Runtime and host services and exports its receipts and Tools,
// the same unit the Go SDK serves.
export class Backend {
  readonly #toolSummary: string | undefined;
  readonly #contributions = new Map<string, Capability>();
  readonly #requirements = new Map<string, Capability>();
  readonly #methods = new Map<string, Bound>();
  readonly #tools = new Map<string, BoundTool>();
  // Frame answers a canceled caller before the command has ended, so a call
  // and a receipt of one command take turns.
  readonly #turns = new Map<string, Promise<void>>();
  #receipts?: ReceiptReader;
  #setup?: (context: SetupContext) => Awaitable<void>;
  #served = false;

  // The summary is the first thing a model reads about the Tools.
  constructor({ toolSummary }: { toolSummary?: string } = {}) {
    this.#toolSummary = toolSummary;
  }

  #assertOpen(): void {
    if (this.#served) throw new Error("plugin: backend declaration is frozen");
  }

  contribute(id: string, contract: Capability): void {
    this.#assertOpen();
    if (
      !validName(id) ||
      id === wire.constants.receiptsExport ||
      id === wire.constants.toolsExport ||
      this.#contributions.has(id)
    )
      throw new Error("plugin: invalid or duplicate contribution");
    this.#contributions.set(id, contract);
  }

  requires(contribution: string, requirement: string, contract: Capability) {
    this.#assertOpen();
    const slot = requirementSlot(contribution, requirement);
    if (
      !this.#contributions.has(contribution) ||
      !validName(requirement) ||
      this.#requirements.has(slot)
    )
      throw new Error("plugin: invalid or duplicate requirement");
    this.#requirements.set(slot, contract);
    return slot;
  }

  #register(bound: Bound): void {
    this.#assertOpen();
    if (this.#methods.has(bound.method.descriptor.name))
      throw new Error("plugin: duplicate method implementation");
    this.#methods.set(bound.method.descriptor.name, bound);
  }

  implement<P, R>(
    method: Method,
    decode: Decoder<P>,
    handler: (context: CallContext, input: P) => Awaitable<R>,
  ): void {
    if (method.admitChunk)
      throw new Error("plugin: a streaming method needs implementStream");
    this.#register({
      method,
      decode,
      handler: handler as Bound["handler"],
    });
  }

  implementStream<P, C, R>(
    method: Method,
    decode: Decoder<P>,
    handler: (
      context: CallContext,
      input: P,
    ) => AsyncIterable<StreamFrame<C, R>>,
  ): void {
    if (!method.admitChunk)
      throw new Error("plugin: a unary method needs implement");
    this.#register({ method, decode, stream: handler as Bound["stream"] });
  }

  // A query changes nothing, so an error of it is a failure the model reads.
  queryTool(descriptor: ToolDescriptor, query: ToolQuery): void {
    this.#tool(descriptor, { query });
  }

  // A command leaves a receipt, the only evidence of what an interrupted call
  // did.
  commandTool<R>(descriptor: ToolDescriptor, command: ToolCommand<R>): void {
    this.#tool(descriptor, { command: command as ToolCommand<unknown> });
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
    )
      throw new Error("plugin: invalid or duplicate Tool");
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

  // Reads what the backend retains for a command, including a command Tool.
  // Without it, the outcome of a command that failed stays unknown.
  receipts(read: ReceiptReader): void {
    this.#assertOpen();
    this.#receipts = read;
  }

  // Setup runs before any call; cleanups it defers run when the unit closes.
  onSetup(handler: (context: SetupContext) => Awaitable<void>): void {
    this.#assertOpen();
    if (this.#setup) throw new Error("plugin: setup is already registered");
    this.#setup = handler;
  }

  #implement(contract: Capability) {
    const handlers: Record<
      string,
      (input: unknown, frame: FrameCallContext<unknown>) => Promise<unknown>
    > = {};
    for (const { name } of contract.portable.descriptor.methods) {
      const bound = this.#methods.get(name);
      if (bound?.method.identity !== contract.portable.method(name).identity)
        throw new Error(`plugin: contribution method ${name} is unimplemented`);
      handlers[name] = (input, frame) => this.#invoke(bound, input, frame);
    }
    return contract.portable.implement(handlers);
  }

  async #invoke(
    bound: Bound,
    input: unknown,
    frame: FrameCallContext<unknown>,
  ): Promise<unknown> {
    const context = callContext(frame, bound.method.descriptor.name, input);
    const call = (): Awaitable<unknown> => {
      context.signal.throwIfAborted();
      const decoded = bound.decode(input);
      return bound.handler
        ? bound.handler(context, decoded)
        : this.#stream(bound.stream!(context, decoded), frame);
    };
    return context.command ? this.#command(context, call) : call();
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
        const retained = await this.#retained(command);
        // Nothing but the refusal tells why a command was not admitted.
        if (!retained && cause instanceof Refusal) throw cause;
        const { reply } = retained ?? neverAdmitted;
        if (!reply) throw cause;
        const answered =
          cause instanceof Refusal &&
          "failure" in reply &&
          reply.failure.code === cause.code;
        if (!answered && !context.signal.aborted)
          report(`command "${method}" failed`, cause);
        return decodeReply(reply);
      }
    });
  }

  async #inTurn<T>(id: string, use: () => Promise<T>): Promise<T> {
    for (let last; (last = this.#turns.get(id));) await last;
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
    return this.#receipts ? this.#receipts(request) : {};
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
      if (final)
        throw new Error("plugin: stream continued after its final result");
      if (part.kind === "result") final = { value: part.value };
      else await frame.emit(part.value);
    }
    if (!final) throw new Error("plugin: stream ended without its result");
    return final.value;
  }

  async #callTool(
    input: unknown,
    frame: FrameCallContext<unknown>,
  ): Promise<ToolResult> {
    const call = input as MethodInputs["call"];
    const tool = this.#tools.get(call.name);
    if (!tool) throw new Refusal("unknown_tool", "plugin: unknown Tool");
    let admitted: unknown;
    try {
      admitted = tool.admitInput(call.arguments);
    } catch (cause) {
      return toolFailure(
        "rejected",
        cause instanceof Error ? cause.message : "invalid Tool arguments",
      );
    }
    const context = callContext(frame, call.name, admitted, call.context);
    if ("command" in tool)
      return commandResult(tool, () =>
        this.#command(context, () => tool.command.execute(context, admitted)),
      );
    try {
      return await admitResult(tool, tool.query(context, admitted));
    } catch (cause) {
      if (cause instanceof Refusal) return refusedTool(cause);
      if (!context.signal.aborted) report(`tool "${tool.name}" failed`, cause);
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

  #toolHandlers() {
    const tools = [...this.#tools.values()];
    if (!this.#receipts && tools.some((tool) => "command" in tool))
      throw new Error("plugin: command Tools require receipts");
    const catalog = freezeJSON({
      ...(this.#toolSummary === undefined
        ? {}
        : { summary: this.#toolSummary }),
      tools: tools.map((tool) => tool.definition),
    });
    return toolsContract.implement({
      list: () => catalog,
      call: (input, frame) => this.#callTool(input, frame),
      receipt: (request) => this.#toolReceipt(request),
    });
  }

  #receiptHandlers() {
    return receiptsContract.implement({
      get: async (request) => {
        const { reply } = await this.#receipt(request);
        return { reply: reply ?? interrupted };
      },
    });
  }

  serve(options: { input?: Readable; output?: Writable } = {}): Promise<void> {
    this.#assertOpen();
    this.#served = true;
    type Slot = ReturnType<typeof collection<PortableCapability>>;
    const imports: Record<string, Slot> = {};
    for (const [slot, contract] of fixedImports)
      imports[slot] = collection(contract);
    for (const [slot, contract] of this.#requirements)
      imports[slot] = collection(contract.portable);
    const exports: Record<string, PortableCapability> = {
      [wire.constants.receiptsExport]: receiptsContract,
      [wire.constants.toolsExport]: toolsContract,
    };
    for (const [id, contract] of this.#contributions)
      exports[id] = contract.portable;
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
          await this.#setup?.(
            Object.freeze({
              signal: lifetime.signal,
              lifetime,
              runtime,
              requirements: Object.freeze(requirements),
              defer: (cleanup: () => Awaitable<void | Release>) =>
                lifetime.cleanup(cleanup),
            }),
          );
          const handlers: Record<string, Handlers<PortableCapability>> = {
            [wire.constants.receiptsExport]: this.#receiptHandlers(),
            [wire.constants.toolsExport]: this.#toolHandlers(),
          };
          for (const [id, contract] of this.#contributions)
            handlers[id] = this.#implement(contract);
          return handlers;
        },
      },
      { ...options, log: report },
    ).catch(endedByHost);
  }
}
