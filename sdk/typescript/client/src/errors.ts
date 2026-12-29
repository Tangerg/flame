import {
  PROBLEM_CODES,
  PROBLEM_RECOVERY,
  type FailureData,
  type HTTPProblem,
  type PluginFailure,
  type Receipt,
} from "@flame/runtime-client/wire";
import type { WireViolation } from "./validation/wireCheck";

type RpcFailureCode = keyof typeof PROBLEM_CODES;

export function isRpcFailure(data: FailureData): data is FailureData & { code: RpcFailureCode } {
  return (
    Object.hasOwn(PROBLEM_CODES, data.code) &&
    data.recovery === PROBLEM_RECOVERY[data.code as RpcFailureCode] &&
    (data.plugin === undefined || data.code === "plugin_refused") &&
    (data.code !== "auth_in_progress" || data.ref !== undefined)
  );
}

/** Describes a failure where a text is required. */
export const failureMessage = ({ code, message = code }: FailureData) => message;

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function isErrorType<Code extends RpcFailureCode>(
  error: unknown,
  code: Code,
): error is RpcError & { readonly data: { code: Code } } {
  return error instanceof RpcError && error.data.code === code;
}

export class OperationFailure extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly plugin?: PluginFailure,
    readonly receipt?: Receipt,
  ) {
    super(message);
    this.name = "OperationFailure";
  }
}

export class RpcError extends Error {
  constructor(
    readonly data: FailureData & { code: RpcFailureCode },
    readonly requestId = data.requestId,
    readonly receipt?: Receipt,
  ) {
    super(failureMessage(data));
    this.name = "RpcError";
  }

  get code() {
    return PROBLEM_CODES[this.data.code];
  }
}

export class RpcStreamError extends RpcError {
  constructor(
    data: FailureData & { code: RpcFailureCode },
    readonly reconnect: boolean,
    requestId?: string,
  ) {
    super(data, requestId);
    this.name = "RpcStreamError";
  }
}

export class RpcTransportError extends Error {
  readonly status?: number;
  readonly requestId?: string;

  readonly problem?: HTTPProblem;

  constructor(
    message: string,
    status?: number,
    requestId?: string,
    options?: ErrorOptions & { problem?: HTTPProblem },
  ) {
    super(message, options);
    this.name = "RpcTransportError";
    this.status = status;
    this.problem = options?.problem;
    this.requestId = requestId;
  }
}

export class RpcCancellationError extends RpcTransportError {
  constructor(reason: unknown) {
    super("aborted", undefined, undefined, { cause: reason });
    this.name = "AbortError";
  }
}

export class RpcConnectionError extends RpcTransportError {
  constructor(message: string, requestId?: string) {
    super(message, undefined, requestId);
    this.name = "RpcConnectionError";
  }
}

/** What the Runtime itself said about a failure, in reply to a call or to an HTTP request. */
export function runtimeFailure(error: unknown): FailureData | undefined {
  if (error instanceof RpcError) return error.data;
  if (error instanceof RpcTransportError) return error.problem?.failure;
}

export class RpcProtocolError extends Error {
  readonly violations: readonly WireViolation[];
  readonly requestId?: string;

  constructor(
    subject: string,
    violations: readonly WireViolation[],
    requestId?: string,
    options?: ErrorOptions,
  ) {
    const detail = violations
      .map((violation) => `${violation.path} ${violation.detail}`)
      .join("; ");
    super(`invalid ${subject}: ${detail}`, options);
    this.name = "RpcProtocolError";
    this.violations = violations;
    this.requestId = requestId;
  }
}

/** Names the one place where an exchange broke the contract. */
export function protocolViolation(
  subject: string,
  path: string,
  detail: string,
  requestId?: string,
  options?: ErrorOptions,
): RpcProtocolError {
  return new RpcProtocolError(subject, [{ path, detail }], requestId, options);
}
