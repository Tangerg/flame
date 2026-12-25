import { bodyCancellation, isPrimaryFailure, retainCleanupFailure } from "./body";
import { errorMessage, failureMessage, RpcConnectionError, RpcProtocolError, RpcTransportError } from "../errors";
import {
  HTTP_HEADERS,
  HTTP_FAILURES,
  RPC_HTTP,
  type HTTPProblem,
} from "@flame/runtime-client/wire";
import { parseJSON } from "@frame/sdk/json";
import { projectWire, validateWire } from "../generated/wire.validate.generated";

const DEFAULT_DOCUMENT_BYTES = 128 * 1024 * 1024;
const httpProblemShape = "HTTPProblem";

export function responseMediaType(response: Response): string | undefined {
  return response.headers.get(HTTP_HEADERS.contentType)?.split(";", 1)[0]?.trim().toLowerCase();
}

function readProblem(text: string, response: Response): HTTPProblem | undefined {
  if (responseMediaType(response) !== RPC_HTTP.problemMediaType) return undefined;
  let document: unknown;
  try {
    document = parseJSON(text);
  } catch {
    return undefined;
  }
  if (validateWire(httpProblemShape, document).length > 0) return undefined;
  const problem = projectWire(httpProblemShape, document) as HTTPProblem;
  const { failure, requestId, supportedRevision } = problem;
  if (
    !requestId ||
    (response.status >= 500 && failure.recorded !== undefined) ||
    response.headers.get(HTTP_HEADERS.requestId) !== requestId ||
    (failure.requestId !== undefined && failure.requestId !== requestId) ||
    failure.plugin !== undefined ||
    !Object.hasOwn(HTTP_FAILURES, failure.code) ||
    (failure.code === "revision_mismatch") !== (supportedRevision !== undefined) ||
    (supportedRevision !== undefined &&
      response.headers.get(HTTP_HEADERS.revision) !== supportedRevision)
  )
    return undefined;
  const spec = HTTP_FAILURES[failure.code as keyof typeof HTTP_FAILURES];
  return spec.status === response.status && spec.recovery === failure.recovery
    ? problem
    : undefined;
}

export function httpFailure(text: string, response: Response): RpcTransportError {
  const problem = readProblem(text, response);
  const requestId = response.headers.get(HTTP_HEADERS.requestId) ?? undefined;
  const detail = problem ? failureMessage(problem.failure) : "transport request failed";
  return new RpcTransportError(
    `http ${response.status}: ${detail}${requestId ? ` (request ${requestId})` : ""}`,
    response.status,
    requestId,
    { problem },
  );
}

export function responseDocumentLimit(configured = DEFAULT_DOCUMENT_BYTES): number {
  if (!Number.isSafeInteger(configured) || configured <= 0)
    throw new RangeError("HTTP document capacity must be a positive safe integer");
  return configured;
}

async function readDocumentBytes(
  reader: ReadableStreamDefaultReader<Uint8Array>,
  limit: number,
  label: string,
  requestId: string | undefined,
  signal: AbortSignal | undefined,
): Promise<Uint8Array<ArrayBuffer>> {
  let content = new Uint8Array(0);
  let used = 0;
  signal?.throwIfAborted();
  for (;;) {
    const chunk = await reader.read();
    signal?.throwIfAborted();
    if (chunk.done) return content.subarray(0, used);
    const needed = used + chunk.value.byteLength;
    if (needed > limit)
      throw new RpcTransportError(
        `${label} exceeds its ${limit}-byte capacity`,
        undefined,
        requestId,
      );
    // Bound retained memory independently of the peer's chunk count.
    if (needed > content.byteLength) {
      const larger = new Uint8Array(Math.min(limit, Math.max(needed, content.byteLength * 2)));
      larger.set(content);
      content = larger;
    }
    content.set(chunk.value, used);
    used = needed;
  }
}

export async function readResponseBytes(
  response: Response,
  limit: number,
  label: string,
  requestId: string | undefined,
  signal?: AbortSignal,
  onCleanupFailure?: (cause: unknown, operation: object) => void,
): Promise<Uint8Array<ArrayBuffer>> {
  if (!response.body) {
    signal?.throwIfAborted();
    return new Uint8Array(0);
  }
  const reader = response.body.getReader();
  const cancellation = bodyCancellation(reader, signal);
  let content: Uint8Array<ArrayBuffer> | undefined;
  let failure: { error: unknown } | undefined;
  const recordCleanupFailure = (cleanup: unknown, operation: object) => {
    if (!failure || !isPrimaryFailure(failure.error, cleanup))
      onCleanupFailure?.(cleanup, operation);
    failure = { error: failure ? retainCleanupFailure(failure.error, cleanup) : cleanup };
  };
  try {
    content = await readDocumentBytes(reader, limit, label, requestId, signal);
  } catch (cause) {
    if (cause instanceof RpcTransportError || signal?.aborted) {
      failure = { error: cause };
    } else {
      const error = new RpcConnectionError(
        `${label} could not be read: ${errorMessage(cause)}`,
        requestId,
      );
      error.cause = cause;
      failure = { error };
    }
  } finally {
    cancellation.detach();
    try {
      if (content === undefined || cancellation.started) await cancellation.cancel(failure?.error);
    } catch (cleanup) {
      recordCleanupFailure(cleanup, cancellation);
    }
    try {
      reader.releaseLock();
    } catch (cleanup) {
      recordCleanupFailure(cleanup, reader);
    }
  }
  if (failure) throw failure.error;
  if (!content) throw new RpcTransportError("Body reader returned no bytes");
  return content;
}

export async function readResponseDocument(
  response: Response,
  limit: number,
  label: string,
  requestId: string | undefined,
  signal?: AbortSignal,
  onCleanupFailure?: (cause: unknown, operation: object) => void,
): Promise<string> {
  const content = await readResponseBytes(
    response,
    limit,
    label,
    requestId,
    signal,
    onCleanupFailure,
  );
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(content);
  } catch (cause) {
    const error = new RpcProtocolError(
      label,
      [{ path: "$", detail: "must contain valid UTF-8" }],
      requestId,
    );
    error.cause = cause;
    throw error;
  }
}
