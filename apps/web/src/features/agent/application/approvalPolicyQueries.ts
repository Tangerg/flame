import type { Policy, EffectiveMode, Rule } from "@flame/runtime-client/wire";
import { createDataQuery, createParameterizedDataQuery } from "@/extensions/dataQuery";

export interface ApprovalRulesQuery {
  sessionId?: string;
}

export type { Rule };

export const APPROVAL_MODE_KEY = "approval-mode";

export const SESSION_APPROVAL_MODE_KEY = "session-approval-mode";

export const APPROVAL_RULES_KEY = "approval-rules";

export const useApprovalMode = createDataQuery<Policy>(APPROVAL_MODE_KEY);

export const useSessionApprovalMode = createParameterizedDataQuery<string, EffectiveMode>(
  SESSION_APPROVAL_MODE_KEY,
);

export const useApprovalRules = createParameterizedDataQuery<ApprovalRulesQuery, Rule[]>(
  APPROVAL_RULES_KEY,
);
