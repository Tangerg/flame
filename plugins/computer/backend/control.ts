import { randomUUID } from "node:crypto";
import { hostname } from "node:os";
import {
  InvocationOrigin,
  InvocationScope,
  canonicalJSON,
  digestJSON,
  originalCommand,
  parseJSON,
  reportFailure,
  type CallContext,
  type Invocation,
} from "@flame/backend-sdk";
import { compileSchema } from "@frame/sdk/node";
import { isJSONObject, projectNumbers } from "@frame/sdk/json";
import type {
  ElicitRequestParams,
  ElicitResult,
} from "@modelcontextprotocol/sdk/types.js";
import type {
  Approval,
  ControlSession,
  ExecuteInput,
  ExecutionResult,
  ReplyInput,
  Snapshot,
} from "../contracts/capability";
import { InvalidPermission, PermissionRequest } from "../contracts/elicitation";
import { LIMITS } from "../contracts/limits";
import {
  type Engine,
  EngineStartupFailure,
  type EngineHooks,
  type EngineResult,
  type EngineSurface,
} from "./engine";
import { callMilliseconds } from "./engineDeadline";
import type { Operations } from "./operations";
import { Session } from "./session";
import type { Configuration } from "./configuration";
import { refusal } from "./refusal";
import { deliverable, type OriginalToolResult } from "./tool-result";

export type EngineConnection = Pick<Engine, "surface" | "call" | "close">;
export type ConnectEngine = (
  config: Configuration,
  hooks: EngineHooks,
) => Promise<EngineConnection>;
type ToolInput = Omit<ExecuteInput, "argumentsJSON"> & {
  arguments: Record<string, unknown>;
};

type Reason = NonNullable<ControlSession["reason"]>;
type PendingPermission = {
  readonly snapshot: Approval;
  readonly request: PermissionRequest;
  readonly answer: (response: ElicitResult) => void;
};
type Resource = {
  readonly session: Session;
  readonly lifetime: AbortController;
  readonly timer: ReturnType<typeof setTimeout>;
  readonly opening: Promise<EngineConnection>;
  engine?: EngineConnection;
  surface?: Readonly<EngineSurface>;
  inputs?: ReadonlyMap<string, ReturnType<typeof compileSchema>>;
  permission?: PendingPermission;
  work?: Promise<EngineResult>;
  disposal?: Promise<void>;
};

function installationInvocation(context: CallContext): Invocation | undefined {
  return context.invocation?.target.scope === InvocationScope.Installation
    ? context.invocation
    : undefined;
}

function capturedCaller(context: CallContext): Invocation {
  const invocation = installationInvocation(context);
  if (!invocation || invocation.origin === InvocationOrigin.Automatic) {
    throw refusal(
      "invocation_required",
      "computer control requires a captured model or human caller",
    );
  }
  return invocation;
}

function humanCaller(context: CallContext): Invocation {
  const invocation = installationInvocation(context);
  if (!invocation || invocation.origin !== InvocationOrigin.Human) {
    throw refusal(
      "human_required",
      "computer control requires the original human caller",
    );
  }
  return invocation;
}

export class Control {
  readonly #config?: Configuration;
  readonly #operations: Operations;
  readonly #signal: AbortSignal;
  readonly #connect: ConnectEngine;
  readonly #host = {
    hostname: hostname(),
    platform: process.platform,
    arch: process.arch,
  };
  readonly #listeners = new Set<() => void>();
  #resource?: Resource;
  #closing?: Promise<void>;
  #failure?: unknown;

  constructor(
    config: Configuration | undefined,
    operations: Operations,
    signal: AbortSignal,
    connect: ConnectEngine,
  ) {
    this.#config = config;
    this.#operations = operations;
    this.#signal = signal;
    this.#connect = connect;
    signal.throwIfAborted();
    signal.addEventListener("abort", this.#shutdown, { once: true });
  }

  readonly #shutdown = (): void => {
    void this.close().catch((cause: unknown) => {
      this.#failure = cause;
    });
  };

  #changed(): void {
    for (const listener of this.#listeners) {
      listener();
    }
  }

  snapshot(): Snapshot {
    const resource = this.#resource;
    return {
      host: { ...this.#host },
      configured: this.#config !== undefined,
      ...(resource
        ? {
            session: {
              ...resource.session.snapshot(),
              ...(resource.permission
                ? { approval: structuredClone(resource.permission.snapshot) }
                : {}),
            },
          }
        : {}),
    };
  }

  async *watch(
    signal: AbortSignal,
  ): AsyncGenerator<
    { kind: "chunk"; value: Snapshot } | { kind: "result"; value: boolean }
  > {
    let dirty = true;
    let resolve: (() => void) | undefined;
    const wake = () => {
      dirty = true;
      resolve?.();
    };
    this.#listeners.add(wake);
    signal.addEventListener("abort", wake, { once: true });
    try {
      for (;;) {
        signal.throwIfAborted();
        if (!dirty) {
          await new Promise<void>((done) => {
            resolve = done;
            if (dirty || signal.aborted) done();
          });
        }
        signal.throwIfAborted();
        resolve = undefined;
        dirty = false;
        yield { kind: "chunk", value: this.snapshot() };
      }
    } finally {
      this.#listeners.delete(wake);
      signal.removeEventListener("abort", wake);
    }
  }

  #current(id?: string): Resource {
    this.#signal.throwIfAborted();
    if (this.#closing) {
      throw refusal("computer_closed", "computer backend is closing");
    }
    const resource = this.#resource;
    if (!resource) {
      throw refusal(
        "session_required",
        "open a computer-control session from the human console first",
      );
    }
    if (id !== undefined) resource.session.assertCurrent(id);
    if (
      resource.session.expired(Date.now()) &&
      !resource.lifetime.signal.aborted
    ) {
      this.#retire(resource, "expired");
    }
    return resource;
  }

  context() {
    const resource = this.#current();
    const session = resource.session.snapshot();
    if (
      !resource.surface ||
      !session.surfaceDigest ||
      !["ready", "executing"].includes(session.state) ||
      resource.lifetime.signal.aborted
    ) {
      throw refusal(
        "computer_unavailable",
        "computer engine has no current usable surface",
      );
    }
    return {
      sessionId: session.id,
      workerId: session.workerId,
      surfaceDigest: session.surfaceDigest,
      expiresAt: session.expiresAt,
      instructions: resource.surface.instructions,
      tools: resource.surface.tools,
      server: {
        info: resource.surface.serverInfo,
        capabilities: resource.surface.capabilities,
      },
      host: { ...this.#host },
    };
  }

  // Observers read the log again when an operation begins and when it ends.
  async #command<T>(
    context: CallContext,
    run: (admit: () => void) => Promise<T>,
  ): Promise<T> {
    capturedCaller(context);
    try {
      return await this.#operations.perform(context, (admit) =>
        run(() => {
          admit();
          this.#changed();
        }),
      );
    } finally {
      this.#changed();
    }
  }

  open(context: CallContext, leaseSeconds: number): Promise<ControlSession> {
    return this.#command(context, async (admit) => {
      humanCaller(context);
      this.#signal.throwIfAborted();
      if (this.#closing) {
        throw refusal("computer_closed", "computer backend is closing");
      }
      const config = this.#config;
      if (!config) {
        throw refusal(
          "engine_unconfigured",
          "select an installed CUA application on the Runtime host first",
        );
      }
      if (
        this.#resource &&
        this.#resource.session.snapshot().state !== "closed"
      ) {
        throw refusal(
          "session_active",
          "close the current computer-control session before opening another",
        );
      }
      const now = Date.now();
      const session = new Session(
        randomUUID(),
        randomUUID(),
        new Date(now).toISOString(),
        new Date(now + leaseSeconds * 1000).toISOString(),
      );
      const lifetime = new AbortController();
      const opening = Promise.withResolvers<EngineConnection>();
      admit();
      const resource: Resource = {
        session,
        lifetime,
        timer: setTimeout(
          () => this.#retire(resource, "expired"),
          leaseSeconds * 1000,
        ),
        opening: opening.promise,
      };
      this.#resource = resource;
      this.#changed();
      const abort = () => this.#retire(resource, "canceled");
      context.signal.addEventListener("abort", abort, { once: true });
      void Promise.resolve()
        .then(() =>
          this.#connect(config, {
            signal: lifetime.signal,
            onElicitation: (params, call) =>
              this.#permission(resource, params, call.signal),
            onRetired: (cause) => {
              if (resource.engine && !resource.disposal) {
                reportFailure("the control engine stopped", cause);
              }
              this.#retire(resource, resource.engine ? "engine" : "startup");
            },
          }),
        )
        .then(opening.resolve, opening.reject);
      try {
        resource.engine = await resource.opening;
        lifetime.signal.throwIfAborted();
        const surface = resource.engine.surface();
        if (
          Buffer.byteLength(canonicalJSON(surface)) > LIMITS.maxSurfaceBytes
        ) {
          throw new Error("computer: engine surface exceeds its bound");
        }
        resource.inputs = new Map(
          surface.tools.map((tool) => [
            tool.name,
            compileSchema(tool.inputSchema),
          ]),
        );
        resource.surface = surface;
        session.connected(digestJSON(surface));
        this.#changed();
        return session.snapshot();
      } catch (cause) {
        this.#retire(resource, "startup");
        await resource.disposal;
        if (session.snapshot().reason !== "startup") {
          throw refusal(
            "engine_unavailable",
            "computer control ended before its engine was ready",
          );
        }
        const failure =
          cause instanceof EngineStartupFailure
            ? cause
            : new EngineStartupFailure("closed", cause);
        reportFailure("the control engine did not start", failure);
        throw refusal("engine_unavailable", failure.message);
      } finally {
        context.signal.removeEventListener("abort", abort);
      }
    });
  }

  #retire(resource: Resource, reason: Reason): void {
    if (resource.disposal) return;
    resource.session.stopping(reason);
    clearTimeout(resource.timer);
    // Publish revocation before aborting callbacks: their synchronous observers
    // must never admit another operation into the retiring worker.
    resource.disposal = Promise.resolve().then(async () => {
      try {
        let engine: EngineConnection | undefined;
        try {
          engine = await resource.opening;
        } catch (cause) {
          if (
            !(cause instanceof EngineStartupFailure) ||
            cause.cleanup !== "closed"
          ) {
            throw cause;
          }
        }
        await engine?.close();
        await resource.work?.catch(() => {});
        resource.session.closed(reason);
      } catch (cause) {
        resource.session.faulted("cleanup");
        this.#failure = cause;
        throw cause;
      } finally {
        this.#changed();
      }
    });
    resource.lifetime.abort(new Error(`computer: control session ${reason}`));
    void resource.disposal.catch(() => {});
    this.#changed();
  }

  closeSession(
    context: CallContext,
    sessionId: string,
  ): Promise<ControlSession> {
    return this.#command(context, async (admit) => {
      humanCaller(context);
      return this.#end(this.#current(sessionId), admit);
    });
  }

  stop(
    context: CallContext,
    sessionId: string,
    operationId: string,
  ): Promise<ControlSession> {
    return this.#command(context, async (admit) => {
      humanCaller(context);
      const resource = this.#current(sessionId);
      resource.session.assertOperation(operationId);
      return this.#end(resource, admit);
    });
  }

  // Control ends before the log records it, so that not even a full disk keeps
  // a person from ending it.
  async #end(resource: Resource, admit: () => void): Promise<ControlSession> {
    this.#retire(resource, "user");
    admit();
    await resource.disposal;
    return resource.session.snapshot();
  }

  async #permission(
    resource: Resource,
    params: ElicitRequestParams,
    signal: AbortSignal,
  ): Promise<ElicitResult> {
    const session = resource.session.snapshot();
    if (
      resource !== this.#resource ||
      session.state !== "executing" ||
      !session.operation ||
      resource.permission ||
      signal.aborted ||
      resource.lifetime.signal.aborted
    ) {
      return { action: "cancel" };
    }
    const requestJSON = canonicalJSON(params);
    const request = new PermissionRequest(requestJSON);
    // Whoever drives Flame's own window can answer its permission requests.
    if (request.native?.app.toLowerCase() === "com.tangerg.flame") {
      return { action: "decline" };
    }
    const lifetime = AbortSignal.any([signal, resource.lifetime.signal]);
    const pending = Promise.withResolvers<ElicitResult>();
    const approval: PendingPermission = {
      snapshot: {
        id: randomUUID(),
        sessionId: session.id,
        operationId: session.operation.id,
        requestJSON,
      },
      request,
      answer: pending.resolve,
    };
    const abort = () => pending.resolve({ action: "cancel" });
    lifetime.addEventListener("abort", abort, { once: true });
    resource.permission = approval;
    this.#changed();
    try {
      if (lifetime.aborted) abort();
      return await pending.promise;
    } finally {
      lifetime.removeEventListener("abort", abort);
      if (resource.permission === approval) resource.permission = undefined;
      this.#changed();
    }
  }

  reply(context: CallContext, input: ReplyInput): Promise<boolean> {
    return this.#command(context, async (admit) => {
      humanCaller(context);
      const resource = this.#current(input.sessionId);
      const pending = resource.permission;
      if (
        !pending ||
        pending.snapshot.id !== input.requestId ||
        resource.lifetime.signal.aborted
      ) {
        throw refusal(
          "permission_retired",
          "computer permission request is no longer pending",
        );
      }
      let response: ElicitResult;
      try {
        response = pending.request.reply(input.responseJSON);
      } catch (cause) {
        if (!(cause instanceof InvalidPermission)) throw cause;
        throw refusal("invalid_permission", cause.message);
      }
      admit();
      resource.permission = undefined;
      pending.answer(response);
      return true;
    });
  }

  async #execute(
    context: CallContext,
    input: ExecuteInput | ToolInput,
    admit: () => void,
  ): Promise<EngineResult> {
    const resource = this.#current(input.sessionId);
    const { engine, inputs } = resource;
    if (!engine || !inputs || resource.lifetime.signal.aborted) {
      throw refusal("computer_unavailable", "computer engine is not available");
    }
    const { id, input: recorded } = originalCommand(context);
    if (recorded.length > LIMITS.maxInputBytes) {
      throw refusal("invalid_arguments", "computer arguments are too large");
    }
    let args: Record<string, unknown>;
    try {
      const exact =
        "arguments" in input ? input.arguments : parseJSON(input.argumentsJSON);
      const projected = projectNumbers(inputs.get(input.tool)!(exact));
      if (!isJSONObject(projected)) throw new Error("they must be an object");
      callMilliseconds(input.tool, projected);
      args = projected;
    } catch (cause) {
      const reason = cause instanceof Error ? `: ${cause.message}` : "";
      throw refusal(
        "invalid_arguments",
        `computer arguments must match the current ${input.tool} input schema${reason}`,
      );
    }
    context.signal.throwIfAborted();
    resource.session.begin(input, {
      id,
      tool: input.tool,
      startedAt: new Date().toISOString(),
    });
    this.#changed();
    let dispatched = false;
    const canceled = () => this.#retire(resource, "canceled");
    const work = Promise.resolve().then(() => {
      if (resource.session.expired(Date.now())) {
        this.#retire(resource, "expired");
        throw refusal(
          "lease_expired",
          "computer control lease expired before dispatch",
        );
      }
      context.signal.throwIfAborted();
      resource.lifetime.signal.throwIfAborted();
      return engine.call(input.tool, args, {
        sessionId: resource.session.id,
        turnId: randomUUID(),
        callId: id,
        onDispatch() {
          admit();
          dispatched = true;
          context.signal.addEventListener("abort", canceled, { once: true });
        },
      });
    });
    resource.work = work;
    try {
      const result = await work;
      if (result.cleanup === "unconfirmed") {
        this.#retire(resource, "cleanup");
      } else {
        resource.session.complete(
          id,
          input.tool === "js_reset" && !result.result.isError
            ? randomUUID()
            : undefined,
        );
      }
      return result;
    } catch (cause) {
      // An operation that never reached the engine left it as it was.
      if (dispatched) {
        this.#retire(resource, "engine");
      } else {
        resource.session.complete(id);
      }
      throw cause;
    } finally {
      context.signal.removeEventListener("abort", canceled);
      this.#changed();
    }
  }

  execute(context: CallContext, input: ExecuteInput): Promise<ExecutionResult> {
    return this.#command(context, async (admit) => ({
      commandId: originalCommand(context).id,
      ...(await this.#execute(context, input, admit)),
    }));
  }

  tool(context: CallContext, input: ToolInput): Promise<OriginalToolResult> {
    return this.#command(context, async (admit) =>
      deliverable((await this.#execute(context, input, admit)).result),
    );
  }

  close(): Promise<void> {
    this.#closing ??= Promise.resolve().then(async () => {
      this.#signal.removeEventListener("abort", this.#shutdown);
      if (this.#resource) {
        this.#retire(this.#resource, "shutdown");
        await this.#resource.disposal;
      }
      if (this.#failure) throw this.#failure;
    });
    return this.#closing;
  }
}
