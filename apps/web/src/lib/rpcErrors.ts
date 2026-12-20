import { failureText as untranslatedFailureText } from "@flame/component-sdk";
import { isErrorType, RpcError, RpcTransportError } from "@flame/runtime-client";
import { t, isMessageKey } from "@/lib/i18n/index";

export function describeFailureCode(code: string | undefined): string | undefined {
  const key = `rpcError.${code}`;
  return code && isMessageKey(key) ? t(key) : undefined;
}

export function runtimeFailure(error: unknown) {
  if (error instanceof RpcError) return error.data;
  if (error instanceof RpcTransportError) return error.problem?.failure;
  return undefined;
}

export function describeRpcError(err: unknown): string | undefined {
  const failure = runtimeFailure(err);
  if (!failure) return undefined;
  if (failure.plugin) return failure.plugin.message;
  const message = describeFailureCode(failure.code);
  return message && failure.field ? `${message} (${failure.field})` : message;
}

export function rpcErrorText(err: unknown): string | undefined {
  return describeRpcError(err) ?? runtimeFailure(err)?.message;
}

export function failureText(err: unknown, fallback: string): string {
  return describeRpcError(err) ?? untranslatedFailureText(err, fallback);
}

export function isUnsupportedMethod(err: unknown): boolean {
  return isErrorType(err, "method_not_found");
}
