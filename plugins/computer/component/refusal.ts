import type { Translate } from "@flame/component-sdk";

/** The control had moved on before the command arrived. */
const OVERTAKEN = new Set([
  "computer_closed",
  "computer_unavailable",
  "lease_expired",
  "operation_retired",
  "permission_retired",
  "session_active",
  "session_replaced",
  "session_required",
  "worker_replaced",
]);

export function refusalText(
  { code, message }: { readonly code: string; readonly message: string },
  t: Translate,
): string {
  if (OVERTAKEN.has(code)) return t("refused.overtaken");
  return code === "receipt_capacity" ? t("log.full") : message;
}
