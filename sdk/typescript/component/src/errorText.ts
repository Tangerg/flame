import { RpcTransportError, runtimeFailure } from "@flame/runtime-client";
import type { FailureData } from "@flame/runtime-client/wire";
import type { Translate } from "./translate";

const words = (t: Translate, code: string) => {
  const key = `rpcError.${code}`;
  const text = t(key);
  return text === key ? undefined : text;
};

/** Codes whose own sentence names what the person has to correct or check. */
const EXPLAINED = [
  "config_invalid",
  "dependency_missing",
  "hooks_invalid",
  "invalid_params",
  "model_unavailable",
  "outcome_unknown",
  "package_invalid",
  "plugin_refused",
  "plugin_unavailable",
  "server_refused",
  "server_unavailable",
];

/** What a problem that the Runtime reports or has recorded means to the person. */
export function problemText(
  problem: Pick<FailureData, "code" | "message" | "field" | "plugin">,
  t: Translate,
): string {
  if (problem.plugin) return problem.plugin.message;
  const { code, field, message } = problem;
  const text = words(t, code);
  if (!text) return message ?? code;
  // The message is English, so it follows only where it is needed.
  const detail = (EXPLAINED.includes(code) && message) || field;
  return detail ? `${text} (${detail})` : text;
}

/** Why something failed, whatever was thrown. */
export function failureText(
  error: unknown,
  t: Translate,
  fallback = t("common.failed"),
): string {
  const problem = runtimeFailure(error);
  if (problem) return problemText(problem, t);
  const unanswered =
    error instanceof RpcTransportError && words(t, "unreachable");
  return unanswered || (error instanceof Error ? error.message : fallback);
}
