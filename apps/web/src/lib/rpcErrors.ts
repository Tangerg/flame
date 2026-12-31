import { failureText as wordedFailureText, problemText } from "@flame/component-sdk";
import { isErrorType, runtimeFailure } from "@flame/runtime-client";
import { isMessageKey, type Translate } from "@/lib/i18n/index";

type Words = Parameters<typeof problemText>[1];

export function describeFailureCode(t: Translate, code: string | undefined): string | undefined {
  const key = `rpcError.${code}`;
  return code && isMessageKey(key) ? t(key) : undefined;
}

/** What the Runtime refused, or nothing when it was not the Runtime that failed. */
export function rpcErrorText(t: Translate, err: unknown): string | undefined {
  const failure = runtimeFailure(err);
  return failure && problemText(failure, t as Words);
}

export function failureText(t: Translate, err: unknown, fallback: string): string {
  return wordedFailureText(err, t as Words, fallback);
}

export function isUnsupportedMethod(err: unknown): boolean {
  return isErrorType(err, "method_not_found");
}
