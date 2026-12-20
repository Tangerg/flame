import type { Policy, EffectiveMode, Rule } from "@flame/runtime-client/wire";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";

import { createParameterizedDataQuery } from "@/extensions/dataQuery";
export interface ApprovalRulesQuery {
  generation: RuntimeConnectionGeneration;
  sessionId?: string;
}

export interface SessionApprovalModeQuery {
  generation: RuntimeConnectionGeneration;
  sessionId: string;
}

export type { Rule };

export const APPROVAL_MODE_KEY = "approval-mode";

export const SESSION_APPROVAL_MODE_KEY = "session-approval-mode";

export const APPROVAL_RULES_KEY = "approval-rules";

export const useApprovalMode = createParameterizedDataQuery<RuntimeConnectionGeneration, Policy>(
  APPROVAL_MODE_KEY,
);

export const useSessionApprovalMode = createParameterizedDataQuery<
  SessionApprovalModeQuery,
  EffectiveMode
>(SESSION_APPROVAL_MODE_KEY);

export const useApprovalRules = createParameterizedDataQuery<ApprovalRulesQuery, Rule[]>(
  APPROVAL_RULES_KEY,
);
