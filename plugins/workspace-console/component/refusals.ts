import {
  failureText,
  OperationFailure,
  type Translate,
} from "@flame/component-sdk";

export function refusalText(error: unknown, t: Translate): string {
  return error instanceof OperationFailure &&
    error.code === "too_many_terminals"
    ? t("tooMany")
    : failureText(error, t);
}
