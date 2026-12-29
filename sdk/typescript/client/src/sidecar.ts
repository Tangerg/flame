import { httpFailure, readResponseDocument, responseDocumentLimit } from "./transports/document";
import { requireRuntimeEndpoint } from "./endpoint";
import { errorMessage, protocolViolation, RpcConnectionError, RpcProtocolError } from "./errors";
import { parseJSON } from "@frame/sdk/json";
import {
  projectHTTPSidecarResponse,
  validateHTTPSidecarResponse,
} from "./generated/wire.validate.generated";
import {
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  type HTTPSidecarEndpointName,
  type HTTPSidecarResponses,
  type LivenessStatus,
  type ReadinessStatus,
  type RuntimeInfo,
} from "@flame/runtime-client/wire";

export type { LivenessStatus, ReadinessStatus, RuntimeInfo } from "@flame/runtime-client/wire";

export interface SidecarClientConfig {
  baseUrl: string;
  maximumResponseBytes?: number;
  fetch?: typeof fetch;
}

export interface SidecarClient {
  info(signal?: AbortSignal): Promise<RuntimeInfo>;
  liveness(signal?: AbortSignal): Promise<LivenessStatus>;
  readiness(signal?: AbortSignal): Promise<ReadinessStatus>;
}

export function createSidecarClient(config: SidecarClientConfig): SidecarClient {
  const documentLimit = responseDocumentLimit(config.maximumResponseBytes);
  const baseUrl = requireRuntimeEndpoint(config.baseUrl);
  const fetchImpl = config.fetch ?? globalThis.fetch.bind(globalThis);

  async function getJson<Endpoint extends HTTPSidecarEndpointName>(
    endpoint: Endpoint,
    signal?: AbortSignal,
  ): Promise<HTTPSidecarResponses[Endpoint]> {
    const specification = HTTP_ENDPOINTS[endpoint];
    const path = specification.path;
    let res: Response;
    try {
      res = await fetchImpl(`${baseUrl}${path}`, {
        method: specification.method,
        redirect: "error",
        headers: { Accept: "application/json" },
        signal,
      });
    } catch (err) {
      const error = new RpcConnectionError(`sidecar ${path}: ${errorMessage(err)}`);
      error.cause = err;
      throw error;
    }
    const requestId = res.headers.get(HTTP_HEADERS.requestId) ?? undefined;
    const text = await readResponseDocument(
      res,
      documentLimit,
      `sidecar ${path} response`,
      requestId,
      signal,
    );
    if (!specification.responseStatuses.some((status) => status === res.status)) {
      throw httpFailure(text, res);
    }
    let json: unknown;
    try {
      json = parseJSON(text);
    } catch (error) {
      throw protocolViolation(
        `sidecar ${path} response`,
        "$",
        `must contain valid JSON: ${errorMessage(error)}`,
        requestId,
      );
    }
    const violations = validateHTTPSidecarResponse(endpoint, json);
    if (violations.length > 0) {
      throw new RpcProtocolError(`sidecar ${path} response`, violations, requestId);
    }
    try {
      return projectHTTPSidecarResponse(endpoint, json) as HTTPSidecarResponses[Endpoint];
    } catch (cause) {
      throw protocolViolation(
        `sidecar ${path} response`,
        "$",
        "number cannot be represented by the typed wire projection",
        requestId,
        { cause },
      );
    }
  }

  return {
    info: (signal) => getJson("info", signal),
    liveness: (signal) => getJson("liveness", signal),
    readiness: (signal) => getJson("readiness", signal),
  };
}
