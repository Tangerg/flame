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
import type { CommandReply } from "./reply.ts";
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

type ReceiptReader = (
  request: ReceiptRequest,
) => Awaitable<CommandReply | undefined>;

export type ToolResult = ReadonlyWire<MethodOutputs["call"]>;
export type ToolOutput = ToolResult["output"];
export type ToolBlock = NonNullable<ToolOutput["content"]>[number];
export type ToolCitation = ReadonlyWire<CallOutputCitation>;
export type ToolMedia = ReadonlyWire<CallOutputMedia>;

// An absent result means the backend retains no outcome for the call.
export type ToolReceipt = ReadonlyWire<MethodOutputs["receipt"]>;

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
  // Omitted for a Tool whose effect is neither safe nor idempotent.
  readonly effect?: "safe" | "idempotent";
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

interface BoundTool {
  readonly definition: unknown;
  readonly admitInput: (value: unknown) => unknown;
  readonly admitOutput?: (value: unknown) => unknown;
  readonly handler: (
    context: CallContext,
    input: unknown,
  ) => Awaitable<ToolResult>;
}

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

export function refusedTool(
  refusal: Pick<Refusal, "code" | "message">,
): ToolResult {
  return {
    output: {
      content: [{ kind: "text", text: refusal.code + ": " + refusal.message }],
    },
    failureKind: "rejected",
  };
}

// A backend is the Frame unit `backend/<name>`. Besides its contributions it
// imports the Runtime and host services and exports its receipts and Tools,
// the same unit the Go SDK serves.
export class Backend {
  readonly #name: string;
  readonly #toolSummary: string | undefined;
  readonly #contributions = new Map<string, Capability>();
  readonly #requirements = new Map<string, Capability>();
  readonly #methods = new Map<string, Bound>();
  readonly #tools = new Map<string, BoundTool>();
  #receipts?: ReceiptReader;
  #toolReceipts?: (request: ReceiptRequest) => Awaitable<ToolReceipt>;
  #setup?: (context: SetupContext) => Awaitable<void>;
  #served = false;

  // The summary is the first thing a model reads about the Tools.
  constructor({ name, toolSummary }: { name: string; toolSummary?: string }) {
    if (!validName(name)) throw new Error("plugin: invalid backend name");
    this.#name = name;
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

  tool(
    descriptor: ToolDescriptor,
    handler: (context: CallContext, input: unknown) => Awaitable<ToolResult>,
  ): void {
    this.#assertOpen();
    const { name, title, description, effect, inputSchema, outputSchema } =
      descriptor;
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
      definition: {
        name,
        title,
        description,
        ...(effect === undefined ? {} : { effect }),
        input_schema: input,
        ...(output === undefined ? {} : { output_schema: output }),
      },
      admitInput: compileSchema(input),
      admitOutput: output === undefined ? undefined : compileSchema(output),
      handler,
    });
  }

  // Without receipts a lost reply stays unknown.
  receipts(handler: ReceiptReader): void {
    this.#assertOpen();
    this.#receipts = handler;
  }

  toolReceipts(
    handler: (request: ReceiptRequest) => Awaitable<ToolReceipt>,
  ): void {
    this.#assertOpen();
    this.#toolReceipts = handler;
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
    frame.signal.throwIfAborted();
    const context = callContext(frame, bound.method.descriptor.name, input);
    const decoded = bound.decode(input);
    if (bound.handler) return await bound.handler(context, decoded);
    let final: { value: unknown } | undefined;
    for await (const part of bound.stream!(context, decoded)) {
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
    const bound = this.#tools.get(call.name);
    if (!bound) throw new Refusal("unknown_tool", "plugin: unknown Tool");
    let admitted: unknown;
    try {
      admitted = bound.admitInput(call.arguments);
    } catch (cause) {
      return {
        output: {
          content: [
            {
              kind: "text",
              text:
                cause instanceof Error
                  ? cause.message
                  : "invalid Tool arguments",
            },
          ],
        },
        failureKind: "rejected",
      };
    }
    const context = callContext(frame, call.name, admitted, call.context);
    let result: ToolResult;
    try {
      result = await bound.handler(context, admitted);
    } catch (cause) {
      if (cause instanceof Refusal) return refusedTool(cause);
      throw cause;
    }
    if (result.failureKind === undefined && bound.admitOutput)
      bound.admitOutput(result.output.details);
    return result;
  }

  #toolHandlers() {
    const catalog = freezeJSON({
      ...(this.#toolSummary === undefined
        ? {}
        : { summary: this.#toolSummary }),
      tools: [...this.#tools.values()].map((tool) => tool.definition),
    });
    const receipts = this.#toolReceipts;
    return toolsContract.implement({
      list: () => catalog,
      call: (input, frame) => this.#callTool(input, frame),
      receipt: (request) => {
        if (!receipts)
          throw new Error("plugin: backend retains no Tool outcome");
        return receipts(receiptRequest(request));
      },
    });
  }

  #receiptHandlers() {
    const receipts = this.#receipts;
    return receiptsContract.implement({
      get: async (request) => {
        if (!receipts)
          throw new Error("plugin: backend retains no command outcome");
        const reply = await receipts(receiptRequest(request));
        return reply === undefined ? {} : { reply };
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
        id: wire.constants.unitPrefix + this.#name,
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
      options,
    );
  }
}
