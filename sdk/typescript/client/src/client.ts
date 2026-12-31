import { canonicalJSON } from "@frame/sdk/json";
import {
  errorMessage,
  isRpcFailure,
  protocolViolation,
  RpcCancellationError,
  RpcConnectionError,
  RpcError,
  RpcProtocolError,
  RpcStreamError,
  RpcTransportError,
} from "./errors";
import { isPluginDeliveryMethod } from "./request";
import { historyMismatch } from "./sessionView";
import { PROBLEM_CODES, STREAM_ERROR, type FailureData } from "@flame/runtime-client/wire";
import type {
  Transport,
  TransportMessageMetadata,
  TransportRequest,
  TransportResponseMetadata,
} from "./transport";
import {
  wireAcknowledgementCheck,
  wireMethodRequiresIdempotency,
  wireMethodReturnsValue,
  isWireStreamingMethodName,
  type WireMethodName,
  type WireParams,
  type WireResult,
} from "@flame/runtime-client/methods";
import {
  projectMethodResult,
  projectNotificationParams,
  projectWire,
  validateMethodResult,
  validateNotificationParams,
  validateWire,
  type WireNotificationName,
  type WireNotificationParams,
} from "./generated/wire.validate.generated";
import {
  JSONRPC_VERSION,
  isResponse,
  type RpcErrorPayload,
  type RpcId,
  type RpcMessage,
  type RpcNotification,
} from "./rpcMessage";

interface StreamConsumer<M extends WireNotificationName> {
  next(
    params: WireNotificationParams[M],
    metadata?: TransportMessageMetadata,
  ): void | Promise<void>;
  fail(error: Error): void;
  end(error?: Error): void;
}

export interface StreamObservation {
  deliver(message: RpcNotification, metadata?: TransportMessageMetadata): void | Promise<void>;
  end(error?: Error): void;
}

export function observeNotifications<M extends WireNotificationName>(
  method: M,
  consumer: StreamConsumer<M>,
): StreamObservation {
  return {
    deliver(message, metadata) {
      const kind = message.method === STREAM_ERROR ? STREAM_ERROR : method;
      if (message.method !== kind) {
        consumer.fail(
          protocolViolation(
            method,
            "$.method",
            "does not match the request's notification method",
            metadata?.requestId,
          ),
        );
        return;
      }
      let params: WireNotificationParams[M];
      try {
        const violations = validateNotificationParams(kind, message.params);
        if (violations.length > 0) {
          throw new RpcProtocolError(`${kind} params`, violations, metadata?.requestId);
        }
        const value = projectNotificationParams(kind, message.params);
        if (kind === STREAM_ERROR) {
          const { failure, reconnect } = value as WireNotificationParams[typeof STREAM_ERROR];
          const requestId = metadata?.requestId;
          if (
            !isRpcFailure(failure) ||
            failure.recorded !== undefined ||
            (requestId !== undefined &&
              failure.requestId !== undefined &&
              requestId !== failure.requestId)
          ) {
            throw protocolViolation(
              kind,
              "$.failure",
              "does not describe this observation",
              requestId,
            );
          }
          consumer.fail(new RpcStreamError(failure, reconnect, requestId));
          return;
        }
        params = value as WireNotificationParams[M];
      } catch (cause) {
        const failure =
          cause instanceof RpcProtocolError
            ? cause
            : protocolViolation(
                `${kind} params`,
                "$",
                "number cannot be represented by the typed wire projection",
                metadata?.requestId,
                { cause },
              );
        consumer.fail(failure);
        return;
      }

      const failDelivery = (cause: unknown) => {
        const failure = new RpcConnectionError(
          `notification consumer failed: ${errorMessage(cause)}`,
          metadata?.requestId,
        );
        failure.cause = cause;
        consumer.fail(failure);
      };
      try {
        return consumer.next(params, metadata)?.catch(failDelivery);
      } catch (cause) {
        failDelivery(cause);
      }
    },
    end: consumer.end,
  };
}

export interface RpcCallOptions<M extends WireMethodName = WireMethodName> {
  signal?: AbortSignal;
  idempotencyKey?: string;
  waitMs?: number;
  idempotencyNamespace?: string;
  realmCredential?: string;
  observe?: (result: WireResult<M>, request: WireParams<M>) => StreamObservation;
  /** Durable command admission must finish before transport can observe the request. */
  beforeDispatch?: () => void;
}

export interface RpcClient {
  call<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    options?: RpcCallOptions<M>,
  ): Promise<WireResult<M>>;
  callJSON<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    options?: Pick<RpcCallOptions, "signal">,
  ): Promise<string>;
  /** Resolves the store for RPC calls and content on the same transport. */
  requestScope(signal?: AbortSignal): string | undefined | Promise<string>;
  close(): Promise<void>;
}

type ResultDelivery = "value" | "json";

// Retain only the requested identity while waiting for a response.
function responseCheck(method: WireMethodName, params: unknown) {
  switch (method) {
    case "sessions.snapshot":
    case "sessions.watch": {
      const { sessionId } = params as WireParams<"sessions.snapshot">;
      return (result: unknown) => {
        const { info, items, requests } = result as WireResult<"sessions.snapshot">;
        const { id, historyId } = info.card.session;
        if (id !== sessionId) return "info.card.session.id";
        const mismatch = historyMismatch({ sessionId, historyId }, items, requests);
        if (mismatch && mismatch !== "requests") return `items.${mismatch}`;
        return mismatch;
      };
    }
    case "items.list": {
      const { sessionId, historyId } = params as WireParams<"items.list">;
      return (result: unknown) =>
        historyMismatch({ sessionId, historyId }, result as WireResult<"items.list">);
    }
    default:
      return wireAcknowledgementCheck(method, params);
  }
}

interface AwaitingResponse {
  state: "awaiting";
  method: WireMethodName;
  delivery: ResultDelivery;
  acknowledgement: ReturnType<typeof responseCheck>;
  resolve: (value: unknown, streamed: boolean) => void;
  reject: (err: unknown) => void;
}

interface ObservingStream {
  state: "observing";
  observation: StreamObservation;
  detach: () => void;
}

type RequestState = AwaitingResponse | ObservingStream;

function rejectWithProblem(
  entry: AwaitingResponse,
  payload: RpcErrorPayload,
  requestId: string | undefined,
): void {
  const violations = validateWire("FailureData", payload.data);
  if (violations.length > 0) {
    entry.reject(new RpcProtocolError(`${entry.method} error`, violations, requestId));
    return;
  }
  let data: FailureData;
  try {
    data = projectWire("FailureData", payload.data) as FailureData;
  } catch (cause) {
    entry.reject(
      protocolViolation(
        `${entry.method} error`,
        "$",
        "number cannot be represented by the typed wire projection",
        requestId,
        { cause },
      ),
    );
    return;
  }
  if (
    !isRpcFailure(data) ||
    payload.code !== PROBLEM_CODES[data.code] ||
    !payload.message ||
    (requestId !== undefined && data.requestId !== undefined && data.requestId !== requestId)
  ) {
    entry.reject(
      protocolViolation(
        `${entry.method} error`,
        "error.data",
        "failure does not match the RPC contract and request",
        requestId,
      ),
    );
    return;
  }
  entry.reject(new RpcError(data, requestId));
}

function settleResult(
  entry: AwaitingResponse,
  result: unknown,
  metadata?: TransportMessageMetadata,
): void {
  const requestId = metadata?.requestId;
  const streamed = metadata?.streamed === true;
  if (
    !streamed &&
    isWireStreamingMethodName(entry.method) &&
    !wireMethodRequiresIdempotency(entry.method)
  ) {
    entry.reject(
      protocolViolation(
        "RPC response",
        "$",
        "successful stream acknowledgement arrived without an event stream",
        requestId,
      ),
    );
    return;
  }
  try {
    const value = readMethodResult(
      entry.method,
      result,
      entry.acknowledgement,
      entry.delivery,
      requestId,
    );
    if (entry.method === "runtime.describe") {
      metadata?.confirmDiscovery?.(result as WireResult<"runtime.describe">);
    }
    entry.resolve(value, streamed);
  } catch (error) {
    entry.reject(error);
  }
}

export function readMethodResult(
  method: WireMethodName,
  result: unknown,
  acknowledge: AwaitingResponse["acknowledgement"],
  delivery: ResultDelivery,
  requestId?: string,
): unknown {
  let violations;
  try {
    violations = validateMethodResult(method, result);
  } catch (cause) {
    throw protocolViolation(
      `${method} result`,
      "$",
      "numeric evidence cannot be validated",
      requestId,
      { cause },
    );
  }
  if (violations.length) throw new RpcProtocolError(`${method} result`, violations, requestId);
  const mismatch = acknowledge?.(result);
  if (mismatch !== undefined) {
    throw protocolViolation(
      `${method} result`,
      `${method}.result.${mismatch}`,
      "must match the request",
      requestId,
    );
  }
  try {
    return delivery === "json"
      ? canonicalJSON(result)
      : wireMethodReturnsValue(method)
        ? projectMethodResult(method, result)
        : undefined;
  } catch (cause) {
    throw protocolViolation(
      `${method} result`,
      "$",
      "number cannot be represented by the typed wire projection",
      requestId,
      { cause },
    );
  }
}

function assertCallOptions<M extends WireMethodName>(
  method: M,
  callOptions: RpcCallOptions<M>,
): void {
  const requiresIdempotency =
    wireMethodRequiresIdempotency(method) || isPluginDeliveryMethod(method);
  if (callOptions.observe && !isWireStreamingMethodName(method)) {
    throw new TypeError("notification observation requires a streaming method");
  }
  if (callOptions.idempotencyKey !== undefined && !requiresIdempotency) {
    throw new TypeError(`${method} does not accept an idempotency key`);
  }
  if (
    (callOptions.idempotencyNamespace !== undefined || callOptions.waitMs !== undefined) &&
    callOptions.idempotencyKey === undefined
  ) {
    throw new TypeError("Command options require an idempotency key");
  }
}

export function createRpcClient(
  transport: Transport,
  negotiatedScope?: () => string | undefined,
  commandWaitMs?: number,
): RpcClient {
  let lastRequestId = 0n;
  const requests = new Map<RpcId, RequestState>();
  const consumers = new Set<Promise<void>>();
  const observerFailures: unknown[] = [];
  let connectionFailure: RpcTransportError | undefined;
  let closePromise: Promise<void> | undefined;

  function requireOpen(): void {
    if (connectionFailure) throw connectionFailure;
  }

  function endRequest(
    request: RequestState,
    error?: Error,
    metadata?: TransportResponseMetadata,
  ): void {
    if (request.state === "awaiting") {
      request.reject(
        error ??
          new RpcTransportError(
            "event stream ended before the call's response",
            undefined,
            metadata?.requestId,
          ),
      );
      return;
    }
    request.detach();
    try {
      request.observation.end(error);
    } catch (cause) {
      observerFailures.push(cause);
    }
  }

  function failConnection(failure: RpcTransportError): void {
    if (connectionFailure) return;
    connectionFailure = failure;
    const outstanding = [...requests.values()];
    requests.clear();
    for (const request of outstanding) {
      endRequest(request, failure);
    }
  }

  const receiveLoop = (async () => {
    try {
      for await (const event of transport.recv()) {
        const request = requests.get(event.requestRpcId);
        if (event.type === "streamEnd") {
          if (request) {
            requests.delete(event.requestRpcId);
            endRequest(request, event.error, event.metadata);
          }
          continue;
        }

        let delivered: void | Promise<void>;
        try {
          delivered =
            request && dispatchMessage(request, event.message, event.requestRpcId, event.metadata);
        } catch (cause) {
          event.consumed?.(Promise.reject(cause));
          throw cause;
        }
        if (delivered) {
          consumers.add(delivered);
          void delivered.then(
            () => consumers.delete(delivered),
            () => consumers.delete(delivered),
          );
        }
        if (event.consumed) {
          event.consumed(delivered ?? Promise.resolve());
        } else if (delivered) {
          void delivered.catch((cause: unknown) =>
            failConnection(new RpcConnectionError(errorMessage(cause))),
          );
        }
      }
      failConnection(new RpcTransportError("transport stream ended"));
    } catch (error) {
      failConnection(new RpcTransportError(`transport recv() failed: ${errorMessage(error)}`));
    }
  })();

  function dispatchMessage(
    request: RequestState,
    message: RpcMessage,
    requestRpcId: RpcId,
    metadata?: TransportMessageMetadata,
  ): void | Promise<void> {
    if (request.state === "observing") {
      if (!isResponse(message)) return request.observation.deliver(message, metadata);
      requests.delete(requestRpcId);
      endRequest(
        request,
        protocolViolation(
          "event stream",
          "$",
          "must contain only notifications after acknowledgement",
          metadata?.requestId,
        ),
      );
      return;
    }

    if (!isResponse(message)) {
      request.reject(
        protocolViolation(
          `${request.method} response`,
          "$",
          "must acknowledge the call before any other message",
          metadata?.requestId,
        ),
      );
      return;
    }
    if (message.id !== requestRpcId) {
      request.reject(
        protocolViolation(
          `${request.method} response`,
          "$.id",
          `must match request id ${requestRpcId}`,
          metadata?.requestId,
        ),
      );
      return;
    }
    if ("error" in message) {
      rejectWithProblem(request, message.error, metadata?.requestId);
    } else {
      settleResult(request, message.result, metadata);
    }
  }

  function requestScope(signal?: AbortSignal) {
    const scope = negotiatedScope?.();
    if (scope || !transport.needsDiscovery) return scope;
    return call("runtime.describe", {}, { signal }).then((discovery) => discovery.scope);
  }

  async function request<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    callOptions: RpcCallOptions<M> = {},
    delivery: ResultDelivery = "value",
  ): Promise<WireResult<M> | string> {
    requireOpen();
    assertCallOptions(method, callOptions);
    const key = callOptions.idempotencyKey;
    const waitMs = callOptions.waitMs ?? commandWaitMs;
    const command =
      key === undefined ? undefined : waitMs === undefined ? { key } : { key, waitMs };
    if (command) {
      const violations = validateWire("CommandIn", command);
      if (violations.length) {
        throw new TypeError(`Invalid command options: ${violations[0]?.detail}`);
      }
    }
    // An already scoped host.seal must reach fetch before the page can go away.
    const owner =
      method === "runtime.describe" ? negotiatedScope?.() : requestScope(callOptions.signal);
    const scope = owner instanceof Promise ? await owner : owner;
    requireOpen();
    if (
      scope !== undefined &&
      callOptions.idempotencyNamespace !== undefined &&
      scope !== callOptions.idempotencyNamespace
    ) {
      throw new TypeError("Command belongs to a different runtime scope");
    }
    const expectedScope = scope ?? callOptions.idempotencyNamespace;
    const id = (++lastRequestId).toString();
    const req: TransportRequest = {
      jsonrpc: JSONRPC_VERSION,
      id,
      method,
      params,
    };

    return new Promise<WireResult<M> | string>((resolve, reject) => {
      const { signal, observe } = callOptions;
      const detach = () => signal?.removeEventListener("abort", onAbort);
      const rejectAwaiting = (error: unknown) => {
        requests.delete(id);
        detach();
        reject(error);
      };
      const onAbort = () => {
        const request = requests.get(id);
        if (request?.state === "awaiting") {
          rejectAwaiting(new RpcCancellationError(signal?.reason));
        } else {
          requests.delete(id);
        }
      };
      requests.set(id, {
        state: "awaiting",
        method,
        delivery,
        acknowledgement: responseCheck(method, req.params),
        resolve: (value, streamed) => {
          if (observe && streamed) {
            let observation: StreamObservation;
            try {
              observation = observe(value as WireResult<M>, params);
            } catch (error) {
              rejectAwaiting(error);
              return;
            }
            requests.set(id, { state: "observing", observation, detach });
          } else {
            requests.delete(id);
            detach();
          }
          resolve(value as WireResult<M> | string);
        },
        reject: rejectAwaiting,
      });

      if (signal) {
        if (signal.aborted) {
          onAbort();
          return;
        }
        signal.addEventListener("abort", onAbort, { once: true });
      }

      const sendFailed = (error: unknown) => {
        const request = requests.get(id);
        if (request?.state === "awaiting") request.reject(error);
      };
      try {
        callOptions.beforeDispatch?.();
        void transport
          .send(req, signal, {
            awaitConsumption: observe !== undefined,
            command,
            realmCredential: callOptions.realmCredential,
            scope: expectedScope,
          })
          .catch(sendFailed);
      } catch (error) {
        sendFailed(error);
      }
    });
  }

  function call<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    options?: RpcCallOptions<M>,
  ): Promise<WireResult<M>> {
    return request(method, params, options) as Promise<WireResult<M>>;
  }
  function callJSON<M extends WireMethodName>(
    method: M,
    params: WireParams<M>,
    options?: Pick<RpcCallOptions, "signal">,
  ): Promise<string> {
    return request(method, params, options, "json") as Promise<string>;
  }

  function close(): Promise<void> {
    if (closePromise) return closePromise;
    const completion = Promise.withResolvers<void>();
    closePromise = completion.promise;
    failConnection(new RpcTransportError("client closed"));
    void (async () => {
      const failures: unknown[] = [];
      try {
        await transport.close();
      } catch (error) {
        failures.push(error);
      }
      try {
        await receiveLoop;
      } catch (error) {
        failures.push(error);
      }
      for (const outcome of await Promise.allSettled(consumers)) {
        if (outcome.status === "rejected") failures.push(outcome.reason);
      }
      failures.push(...observerFailures);
      if (failures.length === 1) throw failures[0];
      if (failures.length > 1) throw new AggregateError(failures, "rpc client shutdown failed");
    })().then(completion.resolve, completion.reject);
    return closePromise;
  }

  return { call, callJSON, requestScope, close };
}
