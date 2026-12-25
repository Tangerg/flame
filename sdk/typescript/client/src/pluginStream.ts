import { verifyCommandReceipt } from "./commandResult";
import { canonicalJSON } from "@frame/sdk/json";
import { observeNotifications, type StreamObservation } from "./client";
import {
  OperationFailure,
  RpcProtocolError,
  RpcConnectionError,
  RpcCancellationError,
  failureMessage,
} from "./errors";
import { MutationLookupError } from "./mutation";
import type {
  MutationReservation,
  PluginCommandInput,
  PluginCommandBinding,
} from "./mutationJournal";
import type { WireCallPath } from "./wireCallPath";
import { lookupPluginCommand, pluginDecision, pluginError, pluginRefusal } from "./pluginResult";
import {
  PLUGIN_CHUNK,
  PLUGIN_RESULT,
  type CallPluginRequest,
  type PluginStart,
  type PluginOutput,
} from "@flame/runtime-client/wire";

type Consumer = (chunk: unknown, signal: AbortSignal) => void | Promise<void>;

function mismatch(path: string): never {
  throw new RpcProtocolError("plugin stream", [
    { path, detail: "does not match the original invocation or stream" },
  ]);
}

async function receiveStream(
  wire: WireCallPath,
  request: CallPluginRequest,
  consume: Consumer,
  parent?: AbortSignal,
  reservation?: MutationReservation,
): Promise<PluginOutput> {
  const controller = new AbortController();
  const signal = parent ? AbortSignal.any([parent, controller.signal]) : controller.signal;
  const done = Promise.withResolvers<PluginOutput>();
  // Cancellation may precede acknowledgement. Observe both failures from the outset.
  const outcome = done.promise.then(
    (value) => ({ value }),
    (error: unknown) => ({ error }),
  );
  const fail = (error: unknown) => {
    if (signal.aborted) return;
    done.reject(reservation ? new MutationLookupError(error) : error);
    controller.abort();
  };
  const abort = () => done.reject(new RpcCancellationError(signal.reason));
  signal.addEventListener("abort", abort, { once: true });
  const observe = (start: PluginStart): StreamObservation => {
    if (
      start.operation !== request.operation ||
      canonicalJSON(start.source) !== canonicalJSON(request.source) ||
      canonicalJSON(start.target) !== canonicalJSON(request.target)
    )
      mismatch("invocation");
    const { receipt } = start;
    if (reservation) {
      if (!receipt) mismatch("receipt");
      verifyCommandReceipt(
        receipt,
        "plugins.stream",
        reservation.idempotencyKey,
        reservation.lookup().namespace,
        request,
      );
    } else if (receipt) mismatch("receipt");
    let next = 0n;
    const end = (error?: Error) =>
      fail(error ?? new RpcConnectionError("plugin stream ended without a result"));
    const chunks = observeNotifications(PLUGIN_CHUNK, {
      async next({ seq, data }) {
        try {
          if (seq !== String(next)) mismatch("seq");
          await consume(data, signal);
          next++;
        } catch (error) {
          fail(error);
        }
      },
      fail,
      end,
    });
    const results = observeNotifications(PLUGIN_RESULT, {
      next(result) {
        try {
          if (receipt) {
            if (
              result.kind !== "command" ||
              !result.decision ||
              canonicalJSON(result.decision.receipt) !== canonicalJSON(receipt)
            )
              mismatch("decision");
            done.resolve(pluginDecision(result.decision, request));
          } else {
            if (result.kind !== "query") mismatch("kind");
            const { failure, value } = result;
            if (failure)
              throw failure.plugin
                ? pluginRefusal(failure.plugin, request)
                : new OperationFailure(failure.code, failureMessage(failure));
            if (!value) mismatch("value");
            done.resolve(value);
          }
        } catch (error) {
          done.reject(error);
        }
        controller.abort();
      },
      fail,
      end,
    });
    return {
      deliver(...args: Parameters<typeof chunks.deliver>) {
        return args[0].method === PLUGIN_RESULT
          ? results.deliver(...args)
          : chunks.deliver(...args);
      },
      end,
    };
  };
  try {
    if (reservation)
      await wire.dispatchCommand("plugins.stream", request, reservation, { signal, observe });
    else await wire.callDirect("plugins.stream", request, { signal, observe });
    const result = await outcome;
    if ("error" in result) throw result.error;
    return result.value;
  } catch (error) {
    throw pluginError(error, request);
  } finally {
    signal.removeEventListener("abort", abort);
    controller.abort();
  }
}

export async function callPluginStream<T>(
  wire: WireCallPath,
  intent: string,
  input: PluginCommandInput,
  prepare: () => Promise<PluginCommandBinding>,
  consume: Consumer,
  decode: (output: unknown) => T,
  signal?: AbortSignal,
): Promise<T> {
  const { request, reservation } = await wire.capturePluginCommand(
    "plugins.stream",
    intent,
    input,
    prepare,
    signal,
  );
  const result = await wire.openMutation(
    "plugins.stream",
    request,
    (prepared, original, attemptSignal) =>
      original.lookup().delivery === "reserved"
        ? receiveStream(wire, prepared, consume, attemptSignal, original)
        : lookupPluginCommand(wire, "plugins.stream", prepared, original, attemptSignal),
    { signal, original: { reserve: () => reservation } },
  );
  return decode(result.output);
}

export async function queryPluginStream<T>(
  wire: WireCallPath,
  request: CallPluginRequest,
  consume: Consumer,
  decode: (output: unknown) => T,
  signal?: AbortSignal,
): Promise<T> {
  return decode((await receiveStream(wire, request, consume, signal)).output);
}
