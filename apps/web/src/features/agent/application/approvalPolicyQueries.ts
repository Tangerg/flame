import type { Policy, EffectiveMode, Rule } from "@flame/runtime-client/wire";
import { createDataQuery, createParameterizedDataQuery } from "@/extensions/dataQuery";

/** The rules that apply in a Session, or in a folder before a Session works there. */
export type ApprovalRulesQuery = { sessionId: string } | { workspaceId: string | undefined };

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
