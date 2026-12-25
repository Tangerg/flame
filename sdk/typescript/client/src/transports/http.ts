import { pluginDecision } from "../pluginResult";
import { verifyCommandReceipt, decisionValue } from "../commandResult";
import { contentDigest, verifyUpload } from "../request";
import { createSidecarClient } from "../sidecar";
import { bodyCancellation, isExpectedAbort, isPrimaryFailure } from "./body";
import {
  httpFailure,
  readResponseDocument,
  readResponseBytes,
  responseDocumentLimit,
  responseMediaType,
} from "./document";
import { endpointAcceptsBearer, requireRuntimeEndpoint } from "../endpoint";
import { isIdempotencyKey } from "../idempotencyKey";
import type { StreamSocket } from "./streamSocket";
import {
  context,
  propagation,
  type Span,
  SpanKind,
  SpanStatusCode,
  trace,
} from "@opentelemetry/api";
import { createParser, type EventSourceMessage } from "eventsource-parser";
import { createPushPullChannel } from "../channel";
import { validateWire, projectWire } from "../generated/wire.validate.generated";
import { parseJSON, stringifyJSON } from "@frame/sdk/json";
import {
  errorMessage,
  RpcConnectionError,
  RpcError,
  RpcProtocolError,
  RpcTransportError,
} from "../errors";
import {
  type Transport,
  type PreparedUpload,
  type TransportEvent,
  type TransportRequest,
  type TransportResponseMetadata,
  type TransportSendOptions,
} from "../transport";
import { isResponse, parseRpcMessage, type RpcResponse } from "../rpcMessage";
import {
  type Content,
  type ContentDecision,
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  PROBLEM_RECOVERY,
  PROTOCOL_VERSION,
  RPC_HTTP,
} from "@flame/runtime-client/wire";
import { isWireStreamingMethodName, WIRE_METHOD_POLICY } from "@flame/runtime-client/methods";
import {
  admitStreamFrame,
  consumedBeforeAbort,
  feedEventStreamText,
  streamReadError,
  utf8StreamDecoder,
  withCleanupFailure,
} from "./eventStream";

const MAXIMUM_EVENT_STREAM_FRAME_CHARACTERS = 128 * 1024 * 1024;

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
  span: Span,
  error: RpcProtocolError,
): Promise<never> {
  endSpan(span, error);
  try {
    await response.body?.cancel();
  } catch (cause) {
    error.cause = cause;
  }
  throw error;
}

function readRPCDocument(text: string, requestId?: string): RpcResponse {
  const invalid = (path: string, detail: string) =>
    new RpcProtocolError("RPC response", [{ path, detail }], requestId);
  if (!text) throw invalid("$", "must not be empty");
  const inbound = parseRpcMessage(text);
  if (!inbound) throw invalid("$", "must contain a valid JSON-RPC envelope");
  if (!isResponse(inbound)) throw invalid("$", "must contain a JSON-RPC response");
  return inbound;
}

export interface BrowserUse {
  readonly credential: string;
  readonly use: string;
}

export interface HttpTransportConfig {
  browser?: BrowserUse;
  baseUrl: string;
  expectedScope?: string;
  localToken?: string;
  fetch?: typeof fetch;
  /** Carries the streaming calls. Without it each one keeps a connection of its own. */
  streams?: StreamSocket;
  maximumResponseBytes?: number;
  maximumEventStreamFrameCharacters?: number;
  maximumEventStreamFrameBytes?: number;
}

function requireExactHeaderValues(headers: Record<string, string>): void {
  // Fetch's byte strings cannot retain the UTF-8 identity Runtime reads from non-ASCII text.
  for (const value of Object.values(headers)) {
    if (!/^[\t\x20-\x7e]+$/u.test(value) || value.trim() !== value)
      throw new TypeError("HTTP request headers must contain exact ASCII field values");
  }
}

export function createHttpTransport(config: HttpTransportConfig): Transport {
  const { localToken, expectedScope, maximumEventStreamFrameBytes, streams } = config;
  let scope: string | undefined;
  const info = createSidecarClient(config);

  async function checkRevision(signal: AbortSignal) {
    const { product, revision } = await info.info(signal);
    if (product !== "flame")
      throw new RpcProtocolError("Runtime info", [{ path: "product", detail: "must be flame" }]);
    if (revision !== PROTOCOL_VERSION)
      throw new RpcError({
        code: "revision_mismatch",
        message: "The endpoint does not support this build's protocol revision",
        recovery: PROBLEM_RECOVERY.revision_mismatch,
        recorded: false,
      });
  }
  const documentLimit = responseDocumentLimit(config.maximumResponseBytes);
  const baseUrl = requireRuntimeEndpoint(config.baseUrl);
  if ((localToken || config.browser) && !endpointAcceptsBearer(baseUrl))
    throw new TypeError("Bearer credentials require HTTPS outside loopback");
  if (localToken) requireExactHeaderValues({ [HTTP_HEADERS.authorization]: localToken });
  const browser = config.browser && Object.freeze({ ...config.browser });
  if (
    browser &&
    (!browser.credential ||
      !browser.use ||
      browser.use.startsWith("plan.") !== Boolean(expectedScope))
  )
    throw new TypeError(
      "Module plans require their host scope. A delegated use must negotiate its own scope",
    );
  const fetchImpl = config.fetch ?? globalThis.fetch.bind(globalThis);
  const maximumEventStreamFrameCharacters =
    config.maximumEventStreamFrameCharacters ?? MAXIMUM_EVENT_STREAM_FRAME_CHARACTERS;
  if (
    !Number.isSafeInteger(maximumEventStreamFrameCharacters) ||
    maximumEventStreamFrameCharacters <= 0
  ) {
    throw new RangeError("event-stream frame capacity must be a positive safe integer");
  }
  if (
    maximumEventStreamFrameBytes !== undefined &&
    (!Number.isSafeInteger(maximumEventStreamFrameBytes) || maximumEventStreamFrameBytes <= 0)
  )
    throw new RangeError("event-stream byte capacity must be a positive safe integer");

  const channel = createPushPullChannel<TransportEvent>({ capacity: 0 });
  const closeController = new AbortController();
  const cleanupFailures = new Map<object, unknown>();
  const activeSends = new Set<Promise<unknown>>();
  const activeDrains = new Set<Promise<void>>();
  let closePromise: Promise<void> | undefined;

  function requestHeaders(extra: Record<string, string>): Record<string, string> {
    const headers: Record<string, string> = { ...extra };
    if (localToken) headers[HTTP_HEADERS.authorization] = `Bearer ${localToken}`;
    if (browser) {
      headers[HTTP_HEADERS.realmCredential] = browser.credential;
      headers[HTTP_HEADERS.use] = browser.use;
    }
    return headers;
  }

  async function drainStream(
    body: ReadableStream<Uint8Array>,
    msg: TransportRequest,
    key: string | undefined,
    metadata: TransportResponseMetadata,
    signal: AbortSignal,
    awaitConsumption: boolean,
  ): Promise<void> {
    const { id: requestId } = msg;
    let streamError: Error | undefined;
    let readFailure: { error: unknown } | undefined;
    let cursor: string | undefined;
    let delivery: Promise<boolean> | undefined;
    const deliver = async (event: EventSourceMessage) => {
      const frame = admitStreamFrame(
        event,
        cursor,
        maximumEventStreamFrameBytes,
        metadata.requestId,
      );
      const message = isResponse(frame) ? projectDecision(frame, msg, key, metadata) : frame;
      const consumed = awaitConsumption ? Promise.withResolvers<void>() : undefined;
      const accepted = await channel.send({
        type: "message",
        message,
        requestRpcId: requestId,
        metadata: { ...metadata, eventStream: { cursor, idSet: event.id !== undefined } },
        ...(consumed ? { consumed: consumed.resolve } : {}),
      });
      if (!accepted) return false;
      if (consumed && !(await consumedBeforeAbort(consumed.promise, signal))) return false;
      return signal?.aborted !== true;
    };
    const parser = createParser({
      onId(id) {
        cursor = id;
      },
      onEvent(event) {
        delivery = deliver(event);
      },
      onError(error) {
        if (error.type !== "max-buffer-size-exceeded") return;
        throw new RpcTransportError(
          `event-stream frame exceeds ${maximumEventStreamFrameCharacters} characters`,
          undefined,
          metadata.requestId,
        );
      },
      maxBufferSize: maximumEventStreamFrameCharacters,
    });
    const feedLine = (line: string) => {
      parser.feed(line);
      const pending = delivery;
      delivery = undefined;
      return pending;
    };
    const reader = body.getReader();
    const cancellation = bodyCancellation(reader, signal);
    const decodeChunk = utf8StreamDecoder(metadata.requestId);
    let bodyComplete = false;
    try {
      signal?.throwIfAborted();
      for (;;) {
        const { done, value } = await reader.read();
        signal?.throwIfAborted();
        if (done) {
          bodyComplete = true;
          break;
        }
        if (!(await feedEventStreamText(decodeChunk(value), feedLine))) {
          return;
        }
      }
      if (!(await feedEventStreamText(decodeChunk(), feedLine))) return;
    } catch (err) {
      readFailure = { error: err };
      streamError = streamReadError(err, signal, metadata.requestId);
    } finally {
      cancellation.detach();
      try {
        if (!bodyComplete || cancellation.started) await cancellation.cancel(streamError);
      } catch (cancelError) {
        // An errored ReadableStream rejects cancel with its original read failure.
        if (!readFailure || !isPrimaryFailure(readFailure.error, cancelError)) {
          cleanupFailures.set(cancellation, cancelError);
          streamError = withCleanupFailure(streamError, cancelError, metadata.requestId);
        }
      }
      reader.releaseLock();
      await channel.send({
        type: "streamEnd",
        requestRpcId: requestId,
        error: streamError,
        metadata,
      });
    }
  }

  async function sendRequest(
    msg: TransportRequest,
    signal?: AbortSignal,
    options: TransportSendOptions = {},
  ): Promise<void> {
    const method = msg.method;
    const url = `${baseUrl}${HTTP_ENDPOINTS.rpc.path}`;
    const requestSignal = signal
      ? AbortSignal.any([signal, closeController.signal])
      : closeController.signal;

    // A saved store is a constraint, never proof that this endpoint was
    // authenticated. Only a negotiated capability set supplies options.scope.
    if (!scope && !options.scope) await checkRevision(requestSignal);
    const headers = rpcHeaders(method, options);
    const key = options.command?.key;
    if (key !== undefined && !isIdempotencyKey(key))
      throw new TypeError("runtime idempotency key is invalid");
    const params = msg.params ?? {};
    if (typeof params !== "object" || Array.isArray(params) || "_command" in params)
      throw new TypeError("Expected named business parameters");
    const body = stringifyJSON({
      ...msg,
      params: key === undefined ? params : { ...params, _command: options.command },
    });
    const span = tracer.startSpan(`rpc ${method}`, {
      kind: SpanKind.CLIENT,
      attributes: { "rpc.system": "jsonrpc", "rpc.method": method },
    });
    propagation.inject(trace.setSpan(context.active(), span), headers);

    let res: Response;
    const request = { headers, body, signal: requestSignal };
    try {
      if (streams && isWireStreamingMethodName(method)) res = await streams.open(request);
      else
        res = await fetchImpl(url, {
          method: HTTP_ENDPOINTS.rpc.method,
          // Let this small authenticated seal request outlive the document.
          keepalive: method === "host.seal",
          redirect: "error",
          ...request,
        });
    } catch (err) {
      endSpan(span, err);
      const error = new RpcConnectionError(`fetch failed: ${errorMessage(err)}`);
      error.cause = err;
      throw error;
    }
    span.setAttribute("rpc.http.status_code", res.status);
    const metadata: TransportResponseMetadata = {
      requestId: res.headers.get(HTTP_HEADERS.requestId) ?? undefined,
    };
    if (metadata.requestId) span.setAttribute("flame.request_id", metadata.requestId);

    const confirmed = res.headers.get(HTTP_HEADERS.scope);
    if (
      res.ok &&
      (!confirmed ||
        (headers[HTTP_HEADERS.scope] && headers[HTTP_HEADERS.scope] !== confirmed) ||
        res.headers.get(HTTP_HEADERS.revision) !== PROTOCOL_VERSION)
    ) {
      return refuseResponse(
        res,
        span,
        new RpcProtocolError(
          "RPC response",
          [{ path: "$", detail: "Runtime did not confirm the protocol revision and scope" }],
          metadata.requestId,
        ),
      );
    }

    if (res.ok && res.status !== RPC_HTTP.callStatus) {
      const err = new RpcProtocolError(
        "RPC response",
        [{ path: "$", detail: `must answer the call, not end it with http ${res.status}` }],
        metadata.requestId,
      );
      return refuseResponse(res, span, err);
    }

    const mediaType = responseMediaType(res);
    if (res.ok && mediaType === RPC_HTTP.streamMediaType)
      return acceptStream(
        res,
        span,
        msg,
        key,
        metadata,
        requestSignal,
        options.awaitConsumption === true,
      );
    if (res.ok && mediaType !== RPC_HTTP.documentMediaType) {
      return refuseResponse(
        res,
        span,
        new RpcProtocolError(
          "RPC response",
          [{ path: "$", detail: "must use application/json for a JSON-RPC document" }],
          metadata.requestId,
        ),
      );
    }
    return acceptDocument(res, span, msg, metadata, requestSignal, key);
  }

  function bindScope(negotiated?: string) {
    const expected = scope ?? expectedScope;
    if (negotiated !== undefined && expected !== undefined && negotiated !== expected)
      throw new TypeError("Connection belongs to a different runtime scope");
    scope ??= negotiated;
    return scope ?? expectedScope;
  }

  function rpcHeaders(
    method: TransportRequest["method"],
    options: TransportSendOptions,
  ): Record<string, string> {
    const headers = requestHeaders({
      [HTTP_HEADERS.contentType]: RPC_HTTP.documentMediaType,
      [HTTP_HEADERS.method]: method,
      [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
      Accept: isWireStreamingMethodName(method)
        ? `${RPC_HTTP.streamMediaType}, ${RPC_HTTP.documentMediaType}`
        : RPC_HTTP.documentMediaType,
    });
    const bound = bindScope(options.scope);
    if (bound) headers[HTTP_HEADERS.scope] = bound;
    if (options.realmCredential !== undefined) {
      if (browser || !endpointAcceptsBearer(baseUrl) || !bound)
        throw new TypeError("Realm control requires the original trusted connection");
      headers[HTTP_HEADERS.realmCredential] = options.realmCredential;
    }
    requireExactHeaderValues(headers);
    if (browser) {
      headers[HTTP_HEADERS.realmCredential] = browser.credential;
      headers[HTTP_HEADERS.use] = browser.use;
    }
    return headers;
  }

  // The stream's response and events are delivered by the drain, which the
  // transport joins on close.
  async function acceptStream(
    res: Response,
    span: Span,
    msg: TransportRequest,
    key: string | undefined,
    metadata: TransportResponseMetadata,
    requestSignal: AbortSignal,
    awaitConsumption: boolean,
  ): Promise<void> {
    const method = msg.method;
    if (!isWireStreamingMethodName(method)) {
      const err = new RpcProtocolError(
        "RPC response",
        [{ path: "$", detail: `must not be an event stream for non-streaming method ${method}` }],
        metadata.requestId,
      );
      return refuseResponse(res, span, err);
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
    const draining = drainStream(res.body, msg, key, metadata, requestSignal, awaitConsumption);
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
    msg: TransportRequest,
    key: string | undefined,
    metadata: TransportResponseMetadata,
  ): RpcResponse {
    if (
      key === undefined ||
      !WIRE_METHOD_POLICY[msg.method].returnsDecision ||
      !("result" in inbound)
    )
      return inbound;
    const decision = inbound.result;
    const violations = validateWire("CommandDecision", decision);
    if (violations.length)
      throw new RpcProtocolError("Command decision", violations, metadata.requestId);
    const checked = decision as import("@flame/runtime-client/wire").CommandDecision;
    const { receipt } = checked;
    if (msg.method === "plugins.call") {
      const request = msg.params as import("@flame/runtime-client/wire").CallPluginRequest;
      verifyCommandReceipt(receipt, msg.method, key, scope ?? expectedScope, request);
      return { ...inbound, result: pluginDecision(checked, request) };
    }
    verifyCommandReceipt(receipt, msg.method, key, scope ?? expectedScope);
    return { ...inbound, result: decisionValue(checked) };
  }

  async function acceptDocument(
    res: Response,
    span: Span,
    msg: TransportRequest,
    metadata: TransportResponseMetadata,
    requestSignal: AbortSignal,
    key?: string,
  ): Promise<void> {
    let text: string;
    try {
      text = await readResponseDocument(
        res,
        documentLimit,
        "RPC response",
        metadata.requestId,
        requestSignal,
        (cause, operation) => cleanupFailures.set(operation, cause),
      );
    } catch (error) {
      endSpan(span, error);
      throw error;
    }
    if (!res.ok) {
      const err = httpFailure(text, res);
      endSpan(span, err);
      throw err;
    }
    let inbound: RpcResponse;
    try {
      inbound = readRPCDocument(text, metadata.requestId);
      inbound = projectDecision(inbound, msg, key, metadata);
      if (msg.method === "runtime.describe" && inbound.id === msg.id && "result" in inbound) {
        const confirmed = res.headers.get(HTTP_HEADERS.scope);
        const description = inbound.result as Partial<
          import("@flame/runtime-client/wire").DiscoverResponse
        > | null;
        if (
          !confirmed ||
          (scope && scope !== confirmed) ||
          description?.scope !== confirmed ||
          description.revision !== PROTOCOL_VERSION
        )
          throw new RpcProtocolError(
            "runtime.describe",
            [{ path: "$", detail: "Discovery disagrees with the HTTP connection" }],
            metadata.requestId,
          );
        bindScope(confirmed);
      }
    } catch (error) {
      endSpan(span, error);
      throw error;
    }
    if (
      !(await channel.send({
        type: "message",
        message: inbound,
        requestRpcId: msg.id,
        metadata,
      }))
    ) {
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
        )
          cleanupFailures.set(sending, cause);
        activeSends.delete(sending);
      },
    );
    void sendRequest(msg, signal, options).then(completion.resolve, completion.reject);
    return sending;
  }

  function recv(): AsyncIterable<TransportEvent> {
    return channel.iterator();
  }

  async function closeOwnedResources(): Promise<void> {
    channel.close();
    closeController.abort();
    // An admitted send can still hand off a response body to a drain.
    await Promise.allSettled(activeSends);
    await Promise.allSettled(activeDrains);
    if (cleanupFailures.size)
      throw new AggregateError([...cleanupFailures.values()], "http transport cleanup failed");
  }

  function close(): Promise<void> {
    if (closePromise) return closePromise;
    const completion = Promise.withResolvers<void>();
    closePromise = completion.promise;
    void closeOwnedResources().then(completion.resolve, completion.reject);
    return closePromise;
  }

  async function transfer<T>(
    negotiated: string | undefined,
    signal: AbortSignal | undefined,
    run: (scope: string, requestSignal: AbortSignal) => Promise<T>,
  ): Promise<T> {
    const requestSignal = signal
      ? AbortSignal.any([signal, closeController.signal])
      : closeController.signal;
    requestSignal.throwIfAborted();
    const start = () => {
      const bound = bindScope(negotiated);
      if (!bound) throw new TypeError("Content requires a negotiated Runtime scope");
      return run(bound, requestSignal);
    };
    const task = scope ? start() : checkRevision(requestSignal).then(start);
    activeSends.add(task);
    try {
      return await task;
    } finally {
      activeSends.delete(task);
    }
  }

  async function requestContent(
    path: string,
    boundScope: string,
    signal: AbortSignal,
    extra: Record<string, string>,
    body?: Uint8Array<ArrayBuffer>,
    beforeDispatch?: () => void,
  ) {
    const headers = requestHeaders({
      [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
      [HTTP_HEADERS.scope]: boundScope,
      ...extra,
    });
    requireExactHeaderValues(headers);
    signal.throwIfAborted();
    beforeDispatch?.();
    const response = await fetchImpl(baseUrl + path, {
      method: body ? HTTP_ENDPOINTS.stageContent.method : HTTP_ENDPOINTS.readContent.method,
      redirect: "error",
      signal,
      headers,
      body,
    });
    const id = response.headers.get(HTTP_HEADERS.requestId) ?? undefined;
    if (!response.ok) {
      const text = await readResponseDocument(
        response,
        documentLimit,
        "Content refusal",
        id,
        signal,
      );
      throw httpFailure(text, response);
    }
    if (
      response.headers.get(HTTP_HEADERS.revision) !== PROTOCOL_VERSION ||
      response.headers.get(HTTP_HEADERS.scope) !== boundScope
    ) {
      await response.body?.cancel();
      throw new RpcProtocolError(
        "Content",
        [{ path: "$", detail: "Runtime did not confirm the protocol revision and scope" }],
        id,
      );
    }
    return { response, id };
  }

  function stageContent(upload: PreparedUpload, signal?: AbortSignal, beforeDispatch?: () => void) {
    return transfer(upload.scope, signal, async (boundScope, requestSignal) => {
      const { key, purpose, name, mediaType } = upload;
      if (!isIdempotencyKey(key)) throw new TypeError("Invalid upload key");
      const data = new Uint8Array(upload.data);
      const digest = upload.sha256;
      const { response, id } = await requestContent(
        HTTP_ENDPOINTS.stageContent.path,
        boundScope,
        requestSignal,
        {
          Accept: RPC_HTTP.documentMediaType,
          [HTTP_HEADERS.contentType]: mediaType,
          [HTTP_HEADERS.purpose]: purpose,
          [HTTP_HEADERS.idempotencyKey]: key,
          [HTTP_HEADERS.sha256]: digest,
          ...(name !== undefined ? { [HTTP_HEADERS.filename]: encodeURIComponent(name) } : {}),
        },
        data,
        beforeDispatch,
      );
      const text = await readResponseDocument(
        response,
        documentLimit,
        "Content receipt",
        id,
        requestSignal,
      );
      if (
        ![200, 201].includes(response.status) ||
        responseMediaType(response) !== RPC_HTTP.documentMediaType
      )
        throw new RpcProtocolError(
          "Content receipt",
          [{ path: "$", detail: "Invalid response type or status" }],
          id,
        );
      const raw = parseJSON(text);
      const violations = validateWire("ContentDecision", raw);
      if (violations.length) throw new RpcProtocolError("Content receipt", violations, id);
      const result = projectWire("ContentDecision", raw) as ContentDecision;
      return verifyUpload(upload, result, id);
    });
  }

  function readContent(
    { ref, sha256, bytes: size }: Content,
    signal?: AbortSignal,
    negotiated?: string,
  ) {
    return transfer(negotiated, signal, async (boundScope, requestSignal) => {
      if (ref === "." || ref === ".." || !/^[A-Za-z0-9._~-]+$/u.test(ref))
        throw new TypeError("Invalid content reference");
      const { response, id } = await requestContent(
        HTTP_ENDPOINTS.readContent.path.replace("{ref}", ref),
        boundScope,
        requestSignal,
        {},
      );
      const bytes = await readResponseBytes(response, documentLimit, "Content", id, requestSignal);
      if (
        response.status !== 200 ||
        response.headers.get("Content-Length") !== String(bytes.length) ||
        size !== String(bytes.length) ||
        response.headers.get(HTTP_HEADERS.sha256) !== sha256 ||
        sha256 !== (await contentDigest(bytes))
      )
        throw new RpcProtocolError(
          "Content",
          [{ path: "$", detail: "Content integrity check failed" }],
          id,
        );
      return bytes;
    });
  }

  return {
    send,
    recv,
    close,
    content: { stage: stageContent, read: readContent },
    get needsDiscovery() {
      return scope === undefined;
    },
  };
}
