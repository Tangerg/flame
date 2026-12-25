import {
  failureText,
  OperationFailure,
  type Translate,
} from "@flame/component-sdk";

const REFUSED: Readonly<Record<string, string>> = {
  conflict: "refused.changed",
  credential_required: "refused.tokenMissing",
  forbidden: "refused.forbidden",
  not_found: "refused.missing",
  rate_limited: "refused.tooMany",
  unauthorized: "refused.token",
  unreachable: "refused.unreachable",
};

export const refusalCode = (error: unknown) =>
  error instanceof OperationFailure ? error.code : undefined;

export function refusalText(error: unknown, t: Translate): string {
  const key = REFUSED[refusalCode(error) ?? ""];
  return key ? t(key) : failureText(error, t);
}
