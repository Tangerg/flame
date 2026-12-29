import { Refusal } from "@flame/backend-sdk";

/**
 * Every category this backend reports to the model and its callers. A code is a
 * stable branch point, so all raise sites share this one closed spelling.
 */
export type RefusalCode =
  | "computer_closed"
  | "computer_unavailable"
  | "engine_unavailable"
  | "engine_unconfigured"
  | "human_required"
  | "invalid_arguments"
  | "invalid_permission"
  | "invocation_required"
  | "lease_expired"
  | "operation_not_found"
  | "operation_retired"
  | "permission_retired"
  | "session_active"
  | "session_replaced"
  | "session_required"
  | "worker_replaced";

export function refusal(code: RefusalCode, message: string): Refusal {
  return new Refusal(code, message);
}
