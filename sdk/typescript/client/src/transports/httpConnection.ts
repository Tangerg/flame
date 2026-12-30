import {
  HTTP_HEADERS,
  PROBLEM_RECOVERY,
  PROTOCOL_VERSION,
  RPC_HTTP,
} from "@flame/runtime-client/wire";
import { endpointAcceptsBearer, requireRuntimeEndpoint } from "../endpoint";
import { protocolViolation, RpcError } from "../errors";
import { createSidecarClient } from "../sidecar";
import { responseDocumentLimit } from "./document";

export interface BrowserUse {
  readonly credential: string;
  readonly use: string;
}

export interface HttpConnectionConfig {
  browser?: BrowserUse;
  baseUrl: string;
  expectedScope?: string;
  localToken?: string;
  fetch?: typeof fetch;
  maximumResponseBytes?: number;
}

/** What all requests to one Runtime share: its address, credentials and scope. */
export interface HttpConnection {
  readonly baseUrl: string;
  readonly documentLimit: number;
  readonly contentLimit: number;
  readonly fetch: typeof fetch;
  /** Whether the connection may carry the credential of a realm it controls. */
  readonly controlsRealms: boolean;
  /** The confirmed scope, or the expected one until the Runtime has confirmed any. */
  readonly scope: string | undefined;
  readonly scopeConfirmed: boolean;
  /** Settles the scope once, and refuses to change it afterwards. */
  bindScope(negotiated: string | undefined): void;
  checkRevision(signal: AbortSignal): Promise<void>;
  /** Adds the credentials of the connection to the headers of one request. */
  headers(own: Record<string, string>): Record<string, string>;
}

function requireExactHeaderValues(headers: Record<string, string>): void {
  // Fetch's byte strings cannot retain the UTF-8 identity Runtime reads from non-ASCII text.
  for (const value of Object.values(headers)) {
    if (!/^[\t\x20-\x7e]+$/u.test(value) || value.trim() !== value) {
      throw new TypeError("HTTP request headers must contain exact ASCII field values");
    }
  }
}

export function createHttpConnection(config: HttpConnectionConfig): HttpConnection {
  const { localToken, expectedScope } = config;
  const info = createSidecarClient(config);
  const documentLimit = responseDocumentLimit(config.maximumResponseBytes);
  const baseUrl = requireRuntimeEndpoint(config.baseUrl);
  const acceptsBearer = endpointAcceptsBearer(baseUrl);
  if ((localToken || config.browser) && !acceptsBearer) {
    throw new TypeError("Bearer credentials require HTTPS outside loopback");
  }
  if (localToken) requireExactHeaderValues({ [HTTP_HEADERS.authorization]: localToken });
  const browser = config.browser && Object.freeze({ ...config.browser });
  if (
    browser &&
    (!browser.credential ||
      !browser.use ||
      browser.use.startsWith("plan.") !== Boolean(expectedScope))
  ) {
    throw new TypeError(
      "Module plans require their host scope. A delegated use must negotiate its own scope",
    );
  }
  const fetchImpl = config.fetch ?? globalThis.fetch.bind(globalThis);
  let confirmedScope: string | undefined;
  const currentScope = () => confirmedScope ?? expectedScope;

  return {
    baseUrl,
    documentLimit,
    contentLimit: config.maximumResponseBytes ?? RPC_HTTP.maximumContentBytes,
    fetch: (input, init) => fetchImpl(input, init),
    controlsRealms: !browser && acceptsBearer,
    get scope() {
      return currentScope();
    },
    get scopeConfirmed() {
      return confirmedScope !== undefined;
    },
    bindScope(negotiated) {
      const expected = currentScope();
      if (negotiated !== undefined && expected !== undefined && negotiated !== expected) {
        throw new TypeError("Connection belongs to a different runtime scope");
      }
      confirmedScope ??= negotiated;
    },
    async checkRevision(signal) {
      const { product, revision } = await info.info(signal);
      if (product !== "flame") throw protocolViolation("Runtime info", "product", "must be flame");
      if (revision !== PROTOCOL_VERSION) {
        throw new RpcError({
          code: "revision_mismatch",
          message: "The endpoint does not support this build's protocol revision",
          recovery: PROBLEM_RECOVERY.revision_mismatch,
          recorded: false,
        });
      }
    },
    headers(own) {
      const headers: Record<string, string> = { ...own };
      if (localToken) headers[HTTP_HEADERS.authorization] = `Bearer ${localToken}`;
      if (browser) {
        headers[HTTP_HEADERS.realmCredential] = browser.credential;
        headers[HTTP_HEADERS.use] = browser.use;
      }
      requireExactHeaderValues(headers);
      return headers;
    },
  };
}
