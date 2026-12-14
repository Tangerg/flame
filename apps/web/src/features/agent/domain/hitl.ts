import {
  type ApprovalDecision,
  type BuiltinToolName,
  type RememberScopeKind as RememberScope,
} from "@/foundation/protocolValues.generated";
export type { ApprovalDecision, RememberScope };

export type ApprovalSubject =
  { type: "all" } | { type: "exact"; value: string } | { type: "glob"; value: string };

export type ApprovalToolRef =
  | { type: "builtIn"; name: BuiltinToolName }
  | {
      type: "mcp";
      name: string;
      server: {
        name: string;
        origin: { type: "user" } | { type: "installation"; installationId: string };
      };
    };

export type InterruptResumePayload =
  | {
      type: "approval";
      decision: ApprovalDecision;
      editedArgs?: Record<string, unknown>;
      reason?: string;
      remember?: { scope: RememberScope };
    }
  | { type: "answer"; answers: string[][] };

export interface InterruptResumeInput {
  itemId: string;
  response: InterruptResumePayload;
}

export interface InterruptRef {
  sessionId: string;
  rootRunId: string;
  itemId: string;
}
