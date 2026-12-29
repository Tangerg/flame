import { createParser, type EventSourceMessage } from "eventsource-parser";
import {
  errorMessage,
  protocolViolation,
  RpcConnectionError,
  RpcProtocolError,
  RpcTransportError,
} from "../errors";
import {
  isResponse,
  parseRpcMessage,
  type RpcId,
  type RpcMessage,
  type RpcResponse,
} from "../rpcMessage";
import type { TransportEvent, TransportResponseMetadata } from "../transport";
import { bodyCancellation, isExpectedAbort, isPrimaryFailure, retainCleanupFailure } from "./body";

const MAXIMUM_FRAME_CHARACTERS = 128 * 1024 * 1024;

const sseMessageEvent = "rpc";

export interface EventStreamConfig {
  maximumEventStreamFrameCharacters?: number;
  maximumEventStreamFrameBytes?: number;
}

interface FrameLimits {
  readonly characters: number;
  readonly bytes: number | undefined;
}

export function eventStreamFrameLimits({
  maximumEventStreamFrameCharacters: characters = MAXIMUM_FRAME_CHARACTERS,
  maximumEventStreamFrameBytes: bytes,
}: EventStreamConfig): FrameLimits {
  if (!Number.isSafeInteger(characters) || characters <= 0) {
    throw new RangeError("event-stream frame capacity must be a positive safe integer");
  }
  if (bytes !== undefined && (!Number.isSafeInteger(bytes) || bytes <= 0)) {
    throw new RangeError("event-stream byte capacity must be a positive safe integer");
  }
  return { characters, bytes };
}

/** The response of one streaming call and the transport that delivers its frames. */
export interface EventStream {
  readonly body: ReadableStream<Uint8Array>;
  readonly requestRpcId: RpcId;
  readonly metadata: TransportResponseMetadata;
  readonly signal: AbortSignal;
  readonly limits: FrameLimits;
  /** Whether the consumer must settle one frame before the next is read. */
  readonly awaitConsumption: boolean;
  project(response: RpcResponse): RpcResponse;
  /** Returns false when the transport takes no more events. */
  send(event: TransportEvent): Promise<boolean>;
  cleanupFailed(operation: object, cause: unknown): void;
}

function admitFrame(
  event: EventSourceMessage,
  maximumBytes: number | undefined,
  requestId: string | undefined,
): RpcMessage {
  if (
    maximumBytes !== undefined &&
    new TextEncoder().encode(event.data).byteLength > maximumBytes
  ) {
    throw new RpcTransportError(
      "event-stream frame exceeds its byte capacity",
      undefined,
      requestId,
    );
  }
  const invalid = (path: string, detail: string) =>
    protocolViolation("event-stream frame", path, detail, requestId);
  if (event.event !== sseMessageEvent) throw invalid("$.event", "must use the rpc event name");
  if (event.id !== undefined) throw invalid("$.id", "is not part of the stream");
  const message = parseRpcMessage(event.data);
  if (!message) throw invalid("$", "must contain a valid JSON-RPC envelope");
  return message;
}

function utf8StreamDecoder(requestId: string | undefined): (chunk?: Uint8Array) => string {
  const decoder = new TextDecoder("utf-8", { fatal: true });
  return (chunk) => {
    try {
      return decoder.decode(chunk, { stream: chunk !== undefined });
    } catch (cause) {
      throw protocolViolation("event stream", "$", "must contain valid UTF-8", requestId, {
        cause,
      });
    }
  };
}

// The SSE parser dispatches synchronously. Feed at most one line at a time so a
// second frame in the same read cannot outrun the previous consumer.
async function feedText(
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
function consumedBeforeAbort(delivery: Promise<void>, signal: AbortSignal): Promise<boolean> {
  return new Promise<boolean>((resolve, reject) => {
    const abort = () => {
      cleanup();
      resolve(false);
    };
    const cleanup = () => signal.removeEventListener("abort", abort);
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
    if (signal.aborted) {
      resolve(false);
      return;
    }
    signal.addEventListener("abort", abort, { once: true });
  });
}

// A read failure the owner did not cause by aborting becomes the stream's error.
function readError(
  err: unknown,
  signal: AbortSignal,
  requestId: string | undefined,
): Error | undefined {
  if (isExpectedAbort(err, signal)) return undefined;
  const error =
    err instanceof RpcTransportError || err instanceof RpcProtocolError
      ? err
      : new RpcConnectionError(errorMessage(err), requestId);
  if (error !== err) error.cause = err;
  return error;
}

function withCleanupFailure(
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

/** Returns a parser that delivers at most one frame for each line it is fed. */
function frameFeeder(stream: EventStream) {
  const { awaitConsumption, limits, metadata, requestRpcId, signal } = stream;
  let delivery: Promise<boolean> | undefined;
  const deliver = async (event: EventSourceMessage) => {
    const frame = admitFrame(event, limits.bytes, metadata.requestId);
    const message = isResponse(frame) ? stream.project(frame) : frame;
    const consumed = awaitConsumption ? Promise.withResolvers<void>() : undefined;
    const accepted = await stream.send({
      type: "message",
      message,
      requestRpcId,
      metadata: { ...metadata, streamed: true },
      ...(consumed ? { consumed: consumed.resolve } : {}),
    });
    if (!accepted) return false;
    if (consumed && !(await consumedBeforeAbort(consumed.promise, signal))) return false;
    return !signal.aborted;
  };
  const parser = createParser({
    onEvent(event) {
      delivery = deliver(event);
    },
    onError(error) {
      if (error.type !== "max-buffer-size-exceeded") return;
      throw new RpcTransportError(
        `event-stream frame exceeds ${limits.characters} characters`,
        undefined,
        metadata.requestId,
      );
    },
    maxBufferSize: limits.characters,
  });
  return (line: string) => {
    parser.feed(line);
    const pending = delivery;
    delivery = undefined;
    return pending;
  };
}

/** Reads the stream to its end, an error or an abort, and always reports that end. */
export async function drainEventStream(stream: EventStream): Promise<void> {
  const { metadata, signal } = stream;
  let streamError: Error | undefined;
  let readFailure: { error: unknown } | undefined;
  const feedLine = frameFeeder(stream);
  const reader = stream.body.getReader();
  const cancellation = bodyCancellation(reader, signal);
  const decodeChunk = utf8StreamDecoder(metadata.requestId);
  let bodyComplete = false;
  try {
    signal.throwIfAborted();
    for (;;) {
      const { done, value } = await reader.read();
      signal.throwIfAborted();
      if (done) {
        bodyComplete = true;
        break;
      }
      if (!(await feedText(decodeChunk(value), feedLine))) return;
    }
    if (!(await feedText(decodeChunk(), feedLine))) return;
  } catch (err) {
    readFailure = { error: err };
    streamError = readError(err, signal, metadata.requestId);
  } finally {
    cancellation.detach();
    try {
      if (!bodyComplete || cancellation.started) await cancellation.cancel(streamError);
    } catch (cancelError) {
      // An errored ReadableStream rejects cancel with its original read failure.
      if (!readFailure || !isPrimaryFailure(readFailure.error, cancelError)) {
        stream.cleanupFailed(cancellation, cancelError);
        streamError = withCleanupFailure(streamError, cancelError, metadata.requestId);
      }
    }
    reader.releaseLock();
    await stream.send({
      type: "streamEnd",
      requestRpcId: stream.requestRpcId,
      error: streamError,
      metadata,
    });
  }
}
