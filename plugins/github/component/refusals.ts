import {
  failureText,
  OperationFailure,
  settingsAction,
  type Remedy,
  type Translate,
  type WorkbenchContext,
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

/** The token is among the plugin's own settings. */
export const refusalRemedy =
  (context: WorkbenchContext, t: Translate): Remedy =>
  (error) => {
    const code = refusalCode(error);
    return code === "credential_required" || code === "unauthorized"
      ? settingsAction(context, "configuration", t)
      : undefined;
  };
