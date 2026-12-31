import {
  context,
  propagation,
  type Span,
  SpanKind,
  SpanStatusCode,
  trace,
} from "@opentelemetry/api";
import { isWireStreamingMethodName, WIRE_METHOD_POLICY } from "@flame/runtime-client/methods";
import {
  type CallPluginRequest,
  type CommandDecision,
  type DiscoverResponse,
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  PROTOCOL_VERSION,
  RPC_HTTP,
} from "@flame/runtime-client/wire";
import { stringifyJSON } from "@frame/sdk/json";
import { createPushPullChannel } from "../channel";
import { decisionValue, verifyCommandReceipt } from "../commandResult";
import {
  errorMessage,
  protocolViolation,
  RpcConnectionError,
  RpcProtocolError,
  RpcTransportError,
} from "../errors";
import { validateWire } from "../generated/wire.validate.generated";
import { isIdempotencyKey } from "../idempotencyKey";
import { pluginDecision } from "../pluginResult";
import { isResponse, parseRpcMessage, type RpcResponse } from "../rpcMessage";
import type {
  Transport,
  TransportEvent,
  TransportRequest,
  TransportResponseMetadata,
  TransportSendOptions,
} from "../transport";
import { isExpectedAbort } from "./body";
import { httpFailure, readResponseDocument, responseMediaType } from "./document";
import { drainEventStream, type EventStreamConfig, eventStreamFrameLimits } from "./eventStream";
import { createHttpConnection, type HttpConnectionConfig } from "./httpConnection";
import { createContentTransfer } from "./httpContent";
import type { StreamSocket } from "./streamSocket";

export interface HttpTransportConfig extends HttpConnectionConfig, EventStreamConfig {
  /** Carries the streaming calls. Without it each one keeps a connection of its own. */
  streams?: StreamSocket;
}

/** A call that the Runtime has answered with a response. */
interface AnsweredCall {
  readonly msg: TransportRequest;
  readonly key: string | undefined;
  readonly span: Span;
  readonly metadata: TransportResponseMetadata;
  readonly signal: AbortSignal;
  readonly awaitConsumption: boolean;
}

const tracer = trace.getTracer("flame-frontend");

function endSpan(span: Span, err?: unknown): void {
  if (err !== undefined) {
    span.setStatus({
      code: SpanStatusCode.ERROR,
      message: err instanceof Error ? err.message : String(err),
    });
  }
  span.end();
}

async function refuseResponse(
  response: Response,
  { span, metadata }: AnsweredCall,
  detail: string,
): Promise<never> {
  const error = protocolViolation("RPC response", "$", detail, metadata.requestId);
  endSpan(span, error);
  try {
    await response.body?.cancel();
  } catch (cause) {
    error.cause = cause;
  }
  throw error;
}

function readRPCDocument(text: string, requestId?: string): RpcResponse {
  const invalid = (detail: string) => protocolViolation("RPC response", "$", detail, requestId);
  if (!text) throw invalid("must not be empty");
  const inbound = parseRpcMessage(text);
  if (!inbound) throw invalid("must contain a valid JSON-RPC envelope");
  if (!isResponse(inbound)) throw invalid("must contain a JSON-RPC response");
  return inbound;
}

function requestBody(msg: TransportRequest, { command }: TransportSendOptions): string {
  if (command !== undefined && !isIdempotencyKey(command.key)) {
    throw new TypeError("runtime idempotency key is invalid");
  }
  const params = msg.params ?? {};
  if (typeof params !== "object" || Array.isArray(params) || "_command" in params) {
    throw new TypeError("Expected named business parameters");
  }
  return stringifyJSON({
    ...msg,
    params: command === undefined ? params : { ...params, _command: command },
  });
}

export function createHttpTransport(config: HttpTransportConfig): Transport {
  const { streams } = config;
  const connection = createHttpConnection(config);
  const { baseUrl, documentLimit } = connection;
  const frameLimits = eventStreamFrameLimits(config);

  const channel = createPushPullChannel<TransportEvent>({ capacity: 0 });
  const closeController = new AbortController();
  const cleanupFailures = new Map<object, unknown>();
  const activeSends = new Set<Promise<unknown>>();
  const activeDrains = new Set<Promise<void>>();
  let closePromise: Promise<void> | undefined;

  function untilClosed(signal?: AbortSignal): AbortSignal {
    return signal ? AbortSignal.any([signal, closeController.signal]) : closeController.signal;
  }

  function rpcHeaders(
    method: TransportRequest["method"],
    options: TransportSendOptions,
  ): Record<string, string> {
    const headers: Record<string, string> = {
      [HTTP_HEADERS.contentType]: RPC_HTTP.documentMediaType,
      [HTTP_HEADERS.method]: method,
      [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
      Accept: isWireStreamingMethodName(method)
        ? `${RPC_HTTP.streamMediaType}, ${RPC_HTTP.documentMediaType}`
        : RPC_HTTP.documentMediaType,
    };
    connection.bindScope(options.scope);
    const { scope } = connection;
    if (scope) headers[HTTP_HEADERS.scope] = scope;
    if (options.realmCredential !== undefined) {
      if (!connection.controlsRealms || !scope) {
        throw new TypeError("Realm control requires the original trusted connection");
      }
      headers[HTTP_HEADERS.realmCredential] = options.realmCredential;
    }
    return connection.headers(headers);
  }

  async function sendRequest(
    msg: TransportRequest,
    caller?: AbortSignal,
    options: TransportSendOptions = {},
  ): Promise<void> {
    const { method } = msg;
    const signal = untilClosed(caller);

    // A saved store is a constraint, never proof that this endpoint was
    // authenticated. Only a negotiated capability set supplies options.scope.
    if (!connection.scopeConfirmed && !options.scope) await connection.checkRevision(signal);
    const headers = rpcHeaders(method, options);
    const body = requestBody(msg, options);
    const span = tracer.startSpan(`rpc ${method}`, {
      kind: SpanKind.CLIENT,
      attributes: { "rpc.system": "jsonrpc", "rpc.method": method },
    });
    propagation.inject(trace.setSpan(context.active(), span), headers);

    let res: Response;
    const request = { headers, body, signal };
    try {
      if (streams && isWireStreamingMethodName(method)) {
        res = await streams.open(request);
      } else {
        res = await connection.fetch(`${baseUrl}${HTTP_ENDPOINTS.rpc.path}`, {
          method: HTTP_ENDPOINTS.rpc.method,
          // Let this small authenticated seal request outlive the document.
          keepalive: method === "host.seal",
          redirect: "error",
          ...request,
        });
      }
    } catch (err) {
      endSpan(span, err);
      const error = new RpcConnectionError(`fetch failed: ${errorMessage(err)}`);
      error.cause = err;
      throw error;
    }
    span.setAttribute("rpc.http.status_code", res.status);
    const requestId = res.headers.get(HTTP_HEADERS.requestId) ?? undefined;
    if (requestId) span.setAttribute("flame.request_id", requestId);
    return acceptResponse(res, headers[HTTP_HEADERS.scope], {
      msg,
      key: options.command?.key,
      span,
      metadata: { requestId },
      signal,
      awaitConsumption: options.awaitConsumption === true,
    });
  }

  async function acceptResponse(
    res: Response,
    requestedScope: string | undefined,
    call: AnsweredCall,
  ): Promise<void> {
    if (!res.ok) return acceptDocument(res, call);
    const confirmed = res.headers.get(HTTP_HEADERS.scope);
    if (
      !confirmed ||
      (requestedScope && requestedScope !== confirmed) ||
      res.headers.get(HTTP_HEADERS.revision) !== PROTOCOL_VERSION
    ) {
      return refuseResponse(res, call, "Runtime did not confirm the protocol revision and scope");
    }
    if (res.status !== RPC_HTTP.callStatus) {
      return refuseResponse(res, call, `must answer the call, not end it with http ${res.status}`);
    }
    const mediaType = responseMediaType(res);
    if (mediaType === RPC_HTTP.streamMediaType) return acceptStream(res, call);
    if (mediaType !== RPC_HTTP.documentMediaType) {
      return refuseResponse(res, call, "must use application/json for a JSON-RPC document");
    }
    return acceptDocument(res, call);
  }

  // The stream's response and events are delivered by the drain, which the
  // transport joins on close.
  async function acceptStream(res: Response, call: AnsweredCall): Promise<void> {
    const { msg, span, metadata, signal, awaitConsumption } = call;
    if (!isWireStreamingMethodName(msg.method)) {
      return refuseResponse(
        res,
        call,
        `must not be an event stream for non-streaming method ${msg.method}`,
      );
    }
    if (!res.body) {
      const err = new RpcTransportError(
        "event-stream response has no body",
        undefined,
        metadata.requestId,
      );
      endSpan(span, err);
      throw err;
    }
    endSpan(span);
    const draining = drainEventStream({
      body: res.body,
      requestRpcId: msg.id,
      metadata,
      signal,
      limits: frameLimits,
      awaitConsumption,
      project: (response) => projectDecision(response, call),
      send: channel.send,
      cleanupFailed: (operation, cause) => cleanupFailures.set(operation, cause),
    });
    activeDrains.add(draining);
    void draining.then(
      () => activeDrains.delete(draining),
      (cause: unknown) => {
        cleanupFailures.set(draining, cause);
        activeDrains.delete(draining);
      },
    );
  }

  function projectDecision(
    inbound: RpcResponse,
    { msg, key, metadata }: AnsweredCall,
  ): RpcResponse {
    if (
      key === undefined ||
      !WIRE_METHOD_POLICY[msg.method].returnsDecision ||
      !("result" in inbound)
    ) {
      return inbound;
    }
    const violations = validateWire("CommandDecision", inbound.result);
    if (violations.length) {
      throw new RpcProtocolError("Command decision", violations, metadata.requestId);
    }
    const decision = inbound.result as CommandDecision;
    const { scope } = connection;
    if (msg.method === "plugins.call") {
      const request = msg.params as CallPluginRequest;
      verifyCommandReceipt(decision.receipt, msg.method, key, scope, request);
      return { ...inbound, result: pluginDecision(decision, request) };
    }
    verifyCommandReceipt(decision.receipt, msg.method, key, scope);
    return { ...inbound, result: decisionValue(decision) };
  }

  function confirmDiscovery(res: Response, result: unknown, requestId?: string): void {
    const confirmed = res.headers.get(HTTP_HEADERS.scope);
    const description = result as Partial<DiscoverResponse> | null;
    if (
      !confirmed ||
      (connection.scopeConfirmed && connection.scope !== confirmed) ||
      description?.scope !== confirmed ||
      description.revision !== PROTOCOL_VERSION
    ) {
      throw protocolViolation(
        "runtime.describe",
        "$",
        "Discovery disagrees with the HTTP connection",
        requestId,
      );
    }
    connection.bindScope(confirmed);
  }

  async function acceptDocument(res: Response, call: AnsweredCall): Promise<void> {
    const { msg, span, metadata, signal } = call;
    let inbound: RpcResponse;
    try {
      const text = await readResponseDocument(
        res,
        documentLimit,
        "RPC response",
        metadata.requestId,
        signal,
        (cause, operation) => cleanupFailures.set(operation, cause),
      );
      if (!res.ok) throw httpFailure(text, res);
      inbound = projectDecision(readRPCDocument(text, metadata.requestId), call);
      if (msg.method === "runtime.describe" && inbound.id === msg.id && "result" in inbound) {
        confirmDiscovery(res, inbound.result, metadata.requestId);
      }
    } catch (error) {
      endSpan(span, error);
      throw error;
    }
    const delivered = await channel.send({
      type: "message",
      message: inbound,
      requestRpcId: msg.id,
      metadata,
    });
    if (!delivered) {
      const err = new RpcTransportError("transport closed before delivering the RPC response");
      if (closeController.signal.aborted) err.cause = closeController.signal.reason;
      endSpan(span, err);
      throw err;
    }
    endSpan(span);
  }

  function send(
    msg: TransportRequest,
    signal?: AbortSignal,
    options?: TransportSendOptions,
  ): Promise<void> {
    if (channel.closed) return Promise.reject(new RpcTransportError("transport closed"));
    const completion = Promise.withResolvers<void>();
    const sending = completion.promise;
    activeSends.add(sending);
    void sending.then(
      () => activeSends.delete(sending),
      (cause: unknown) => {
        if (
          closePromise &&
          !isExpectedAbort(cause, closeController.signal) &&
          (!signal || !isExpectedAbort(cause, signal))
        ) {
          cleanupFailures.set(sending, cause);
        }
        activeSends.delete(sending);
      },
    );
    void sendRequest(msg, signal, options).then(completion.resolve, completion.reject);
    return sending;
  }

  async function closeOwnedResources(): Promise<void> {
    channel.close();
    closeController.abort();
    // An admitted send can still hand off a response body to a drain.
    await Promise.allSettled(activeSends);
    await Promise.allSettled(activeDrains);
    if (cleanupFailures.size) {
      throw new AggregateError([...cleanupFailures.values()], "http transport cleanup failed");
    }
  }

  function close(): Promise<void> {
    if (closePromise) return closePromise;
    const completion = Promise.withResolvers<void>();
    closePromise = completion.promise;
    void closeOwnedResources().then(completion.resolve, completion.reject);
    return closePromise;
  }

  return {
    send,
    recv: channel.iterator,
    close,
    content: createContentTransfer(connection, untilClosed, activeSends),
    get needsDiscovery() {
      return !connection.scopeConfirmed;
    },
  };
}
