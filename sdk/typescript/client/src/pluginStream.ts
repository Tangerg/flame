import { verifyCommandReceipt } from "./commandResult";
import { canonicalJSON } from "@frame/sdk/json";
import { observeNotifications, type StreamObservation } from "./client";
import {
  failureMessage,
  OperationFailure,
  protocolViolation,
  RpcCancellationError,
  RpcConnectionError,
} from "./errors";
import { MutationLookupError } from "./mutation";
import type { MutationAttempt, PluginCommandInput, PluginCommandBinding } from "./mutationJournal";
import type { WireCallPath } from "./wireCallPath";
import { lookupPluginCommand, pluginDecision, pluginRefusal } from "./pluginResult";
import {
  PLUGINS_STREAM_EVENT,
  type CallPluginRequest,
  type PluginStart,
  type PluginOutput,
} from "@flame/runtime-client/wire";

type Consumer = (chunk: unknown, signal: AbortSignal) => void | Promise<void>;

function mismatch(path: string): never {
  throw protocolViolation(
    "plugin stream",
    path,
    "does not match the original invocation or stream",
  );
}

async function receiveStream(
  wire: WireCallPath,
  request: CallPluginRequest,
  consume: Consumer,
  parent?: AbortSignal,
  attempt?: MutationAttempt,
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
    done.reject(attempt ? new MutationLookupError(error) : error);
    controller.abort();
  };
  const abort = () => done.reject(new RpcCancellationError(signal.reason));
  signal.addEventListener("abort", abort, { once: true });
  const observe = (start: PluginStart, binding: CallPluginRequest): StreamObservation => {
    if (
      start.operation !== binding.operation ||
      canonicalJSON(start.source) !== canonicalJSON(binding.source) ||
      canonicalJSON(start.target) !== canonicalJSON(binding.target)
    ) {
      mismatch("invocation");
    }
    const { receipt } = start;
    if (attempt) {
      if (!receipt) mismatch("receipt");
      verifyCommandReceipt(
        receipt,
        "plugins.stream",
        attempt.idempotencyKey,
        attempt.namespace,
        binding,
      );
    } else if (receipt) {
      mismatch("receipt");
    }
    let next = 0n;
    const end = (error?: Error) =>
      fail(error ?? new RpcConnectionError("plugin stream ended without a result"));
    return observeNotifications(PLUGINS_STREAM_EVENT, {
      async next(event) {
        if (event.chunk) {
          try {
            if (event.chunk.seq !== String(next)) mismatch("seq");
            await consume(event.chunk.data, signal);
            next++;
          } catch (error) {
            fail(error);
          }
          return;
        }
        const result = event.result;
        try {
          if (receipt) {
            if (
              result.kind !== "command" ||
              !result.decision ||
              canonicalJSON(result.decision.receipt) !== canonicalJSON(receipt)
            ) {
              mismatch("decision");
            }
            done.resolve(pluginDecision(result.decision, binding));
          } else {
            if (result.kind !== "query") mismatch("kind");
            const { failure, value } = result;
            if (failure) {
              throw failure.plugin
                ? pluginRefusal(failure.plugin, binding)
                : new OperationFailure(failure.code, failureMessage(failure));
            }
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
  };
  try {
    if (attempt) {
      await wire.dispatchCommand("plugins.stream", request, attempt, { signal, observe });
    } else {
      await wire.callDirect("plugins.stream", request, { signal, observe });
    }
    const result = await outcome;
    if ("error" in result) throw result.error;
    return result.value;
  } finally {
    signal.removeEventListener("abort", abort);
    controller.abort();
  }
}

/** Stream a plugin command, looking up a retained receipt when retrying an uncertain outcome. */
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
  const result = await reservation.run(
    (attempt) =>
      attempt.needsLookup
        ? lookupPluginCommand(wire.callDirect, "plugins.stream", request, attempt)
        : receiveStream(wire, request, consume, attempt.signal, attempt),
    signal,
  );
  return decode(result.output);
}

/** Deliver query chunks in order and decode the final reply. */
export async function queryPluginStream<T>(
  wire: WireCallPath,
  request: CallPluginRequest,
  consume: Consumer,
  decode: (output: unknown) => T,
  signal?: AbortSignal,
): Promise<T> {
  return decode((await receiveStream(wire, request, consume, signal)).output);
}
