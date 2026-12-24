import {
  failureText as wordedFailureText,
  problemText,
  type Translate,
} from "@flame/component-sdk";
import { isErrorType, runtimeFailure } from "@flame/runtime-client";
import { isMessageKey, t, type MessageKey } from "@/lib/i18n/index";

const words: Translate = (key, params) => t(key as MessageKey, params);

export function describeFailureCode(code: string | undefined): string | undefined {
  const key = `rpcError.${code}`;
  return code && isMessageKey(key) ? t(key) : undefined;
}

/** What the Runtime refused, or nothing when it was not the Runtime that failed. */
export function rpcErrorText(err: unknown): string | undefined {
  const failure = runtimeFailure(err);
  return failure && problemText(failure, words);
}

export function failureText(err: unknown, fallback: string): string {
  return wordedFailureText(err, words, fallback);
}

export function isUnsupportedMethod(err: unknown): boolean {
  return isErrorType(err, "method_not_found");
}
