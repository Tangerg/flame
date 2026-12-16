import { isExpectedAbort, retainCleanupFailure } from "./body";
import { type EventSourceMessage } from "eventsource-parser";
import { errorMessage, RpcConnectionError, RpcProtocolError, RpcTransportError } from "../errors";
import { isResponse, parseRpcMessage, type RpcMessage } from "../rpcMessage";

const sseMessageEvent = "message";

export function admitStreamFrame(
  event: EventSourceMessage,
  cursor: string | undefined,
  maximumFrameBytes: number | undefined,
  requestId: string | undefined,
): RpcMessage {
  if (
    maximumFrameBytes !== undefined &&
    new TextEncoder().encode(event.data).byteLength > maximumFrameBytes
  )
    throw new RpcTransportError(
      "event-stream frame exceeds its byte capacity",
      undefined,
      requestId,
    );
  const invalid = (path: string, detail: string) =>
    new RpcProtocolError("event-stream frame", [{ path, detail }], requestId);
  if (event.event !== undefined && event.event !== sseMessageEvent)
    throw invalid("$.event", "must use the default event name");
  const message = parseRpcMessage(event.data);
  if (!message) throw invalid("$", "must contain a valid JSON-RPC envelope");
  if (cursor && isResponse(message)) throw invalid("$.id", "is only valid on event notifications");
  return message;
}

export function utf8StreamDecoder(requestId: string | undefined): (chunk?: Uint8Array) => string {
  const decoder = new TextDecoder("utf-8", { fatal: true });
  return (chunk) => {
    try {
      return decoder.decode(chunk, { stream: chunk !== undefined });
    } catch (cause) {
      const error = new RpcProtocolError(
        "event stream",
        [{ path: "$", detail: "must contain valid UTF-8" }],
        requestId,
      );
      error.cause = cause;
      throw error;
    }
  };
}

// The SSE parser dispatches synchronously. Feed at most one line at a time so a
// second frame in the same read cannot outrun the previous consumer.
export async function feedEventStreamText(
  text: string,
  feedLine: (line: string) => Promise<boolean> | undefined,
): Promise<boolean> {
  const newline = /\r\n|[\r\n]/g;
  let start = 0;
  while (start < text.length) {
    const end = newline.test(text) ? newline.lastIndex : text.length;
    const delivery = feedLine(text.slice(start, end));
    if (delivery !== undefined && !(await delivery)) return false;
    start = end;
  }
  return true;
}

// Resolves false when the caller abandons the stream before its consumer
// settles the delivered event; a consumer failure still rejects.
export function consumedBeforeAbort(
  delivery: Promise<void>,
  signal?: AbortSignal,
): Promise<boolean> {
  return new Promise<boolean>((resolve, reject) => {
    const abort = () => {
      cleanup();
      resolve(false);
    };
    const cleanup = () => signal?.removeEventListener("abort", abort);
    void delivery.then(
      () => {
        cleanup();
        resolve(true);
      },
      (error: unknown) => {
        cleanup();
        reject(error);
      },
    );
    if (signal?.aborted) {
      resolve(false);
      return;
    }
    signal?.addEventListener("abort", abort, { once: true });
  });
}

// A read failure the owner did not cause by aborting becomes the stream's error.
export function streamReadError(
  err: unknown,
  signal: AbortSignal | undefined,
  requestId: string | undefined,
): Error | undefined {
  if (signal && isExpectedAbort(err, signal)) return undefined;
  const error =
    err instanceof RpcTransportError || err instanceof RpcProtocolError
      ? err
      : new RpcConnectionError(errorMessage(err), requestId);
  if (error !== err) error.cause = err;
  return error;
}

export function withCleanupFailure(
  streamError: Error | undefined,
  cancelError: unknown,
  requestId: string | undefined,
): Error {
  if (streamError) {
    retainCleanupFailure(streamError, cancelError);
    return streamError;
  }
  const error = new RpcConnectionError("response body cancellation failed", requestId);
  error.cause = cancelError;
  return error;
}
