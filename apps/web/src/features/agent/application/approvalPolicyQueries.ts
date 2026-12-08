import { type ApprovalRuleDecision } from "@/foundation/protocolValues.generated";
import { type SessionApprovalModeResult } from "@flame/runtime-client/wire";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";

import { createParameterizedDataQuery } from "@/extensions/dataQuery";
import {
  type ApprovalModeResult,
  type ApprovalSubject,
  type ApprovalToolRef,
  type RememberScope,
} from "@/features/agent/domain/hitl";
export interface ApprovalRulesQuery {
  generation: RuntimeConnectionGeneration;
  sessionId?: string;
}

export interface SessionApprovalModeQuery {
  generation: RuntimeConnectionGeneration;
  sessionId: string;
}

export interface ApprovalRuleSummary {
  id: string;
  scope: RememberScope;
  tool: ApprovalToolRef;
  modelName: string;
  stale: boolean;
  subject: ApprovalSubject;
  dir?: string;
  decision: ApprovalRuleDecision;
}

export const APPROVAL_MODE_KEY = "approval-mode";

export const SESSION_APPROVAL_MODE_KEY = "session-approval-mode";

export const APPROVAL_RULES_KEY = "approval-rules";

export const useApprovalMode = createParameterizedDataQuery<
  RuntimeConnectionGeneration,
  ApprovalModeResult
>(APPROVAL_MODE_KEY);

export const useSessionApprovalMode = createParameterizedDataQuery<
  SessionApprovalModeQuery,
  SessionApprovalModeResult
>(SESSION_APPROVAL_MODE_KEY);

export const useApprovalRules = createParameterizedDataQuery<
  ApprovalRulesQuery,
  ApprovalRuleSummary[]
>(APPROVAL_RULES_KEY);
