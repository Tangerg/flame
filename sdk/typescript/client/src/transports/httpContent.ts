import {
  type ContentDecision,
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  PROTOCOL_VERSION,
  RPC_HTTP,
} from "@flame/runtime-client/wire";
import { parseJSON } from "@frame/sdk/json";
import { protocolViolation, RpcProtocolError } from "../errors";
import { projectWire, validateWire } from "../generated/wire.validate.generated";
import { isIdempotencyKey } from "../idempotencyKey";
import { contentDigest, verifyUpload } from "../request";
import type { Transport } from "../transport";
import {
  httpFailure,
  readResponseBytes,
  readResponseDocument,
  responseMediaType,
} from "./document";
import type { HttpConnection } from "./httpConnection";

interface BoundTransfer {
  readonly scope: string;
  readonly signal: AbortSignal;
}

interface ContentBody {
  readonly data: Uint8Array<ArrayBuffer>;
  readonly beforeDispatch?: () => void;
}

/** Moves files beside the RPC calls of a transport, which joins the active transfers on close. */
export function createContentTransfer(
  connection: HttpConnection,
  untilClosed: (signal?: AbortSignal) => AbortSignal,
  active: Set<Promise<unknown>>,
): Transport["content"] {
  const { baseUrl, documentLimit, contentLimit } = connection;

  async function transfer<T>(
    negotiated: string | undefined,
    caller: AbortSignal | undefined,
    run: (bound: BoundTransfer) => Promise<T>,
  ): Promise<T> {
    const signal = untilClosed(caller);
    signal.throwIfAborted();
    const start = () => {
      connection.bindScope(negotiated);
      const { scope } = connection;
      if (!scope) throw new TypeError("Content requires a negotiated Runtime scope");
      return run({ scope, signal });
    };
    const task = connection.scopeConfirmed ? start() : connection.checkRevision(signal).then(start);
    active.add(task);
    try {
      return await task;
    } finally {
      active.delete(task);
    }
  }

  async function request(
    path: string,
    { scope, signal }: BoundTransfer,
    own: Record<string, string>,
    body?: ContentBody,
  ) {
    const headers = connection.headers({
      [HTTP_HEADERS.revision]: PROTOCOL_VERSION,
      [HTTP_HEADERS.scope]: scope,
      ...own,
    });
    signal.throwIfAborted();
    body?.beforeDispatch?.();
    const response = await connection.fetch(baseUrl + path, {
      method: body ? HTTP_ENDPOINTS.stageContent.method : HTTP_ENDPOINTS.readContent.method,
      redirect: "error",
      signal,
      headers,
      body: body?.data,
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
      response.headers.get(HTTP_HEADERS.scope) !== scope
    ) {
      await response.body?.cancel();
      throw protocolViolation(
        "Content",
        "$",
        "Runtime did not confirm the protocol revision and scope",
        id,
      );
    }
    return { response, id };
  }

  return {
    stage(upload, caller, beforeDispatch) {
      return transfer(upload.scope, caller, async (bound) => {
        const { key, purpose, name, mediaType, sha256 } = upload;
        if (!isIdempotencyKey(key)) throw new TypeError("Invalid upload key");
        const { response, id } = await request(
          HTTP_ENDPOINTS.stageContent.path,
          bound,
          {
            Accept: RPC_HTTP.documentMediaType,
            [HTTP_HEADERS.contentType]: mediaType,
            [HTTP_HEADERS.purpose]: purpose,
            [HTTP_HEADERS.idempotencyKey]: key,
            [HTTP_HEADERS.sha256]: sha256,
            ...(name !== undefined ? { [HTTP_HEADERS.filename]: encodeURIComponent(name) } : {}),
          },
          { data: new Uint8Array(upload.data), beforeDispatch },
        );
        const text = await readResponseDocument(
          response,
          documentLimit,
          "Content receipt",
          id,
          bound.signal,
        );
        if (
          ![200, 201].includes(response.status) ||
          responseMediaType(response) !== RPC_HTTP.documentMediaType
        ) {
          throw protocolViolation("Content receipt", "$", "Invalid response type or status", id);
        }
        const raw = parseJSON(text);
        const violations = validateWire("ContentDecision", raw);
        if (violations.length) throw new RpcProtocolError("Content receipt", violations, id);
        return verifyUpload(upload, projectWire("ContentDecision", raw) as ContentDecision, id);
      });
    },
    read({ ref, sha256, bytes: size }, caller, negotiated) {
      return transfer(negotiated, caller, async (bound) => {
        if (ref === "." || ref === ".." || !/^[A-Za-z0-9._~-]+$/u.test(ref)) {
          throw new TypeError("Invalid content reference");
        }
        const { response, id } = await request(
          HTTP_ENDPOINTS.readContent.path.replace("{ref}", ref),
          bound,
          {},
        );
        const bytes = await readResponseBytes(response, contentLimit, "Content", id, bound.signal);
        if (
          response.status !== 200 ||
          response.headers.get("Content-Length") !== String(bytes.length) ||
          size !== String(bytes.length) ||
          response.headers.get(HTTP_HEADERS.sha256) !== sha256 ||
          sha256 !== (await contentDigest(bytes))
        ) {
          throw protocolViolation("Content", "$", "Content integrity check failed", id);
        }
        return bytes;
      });
    },
  };
}
