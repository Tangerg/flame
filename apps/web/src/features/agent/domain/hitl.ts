import type { Answer, ApprovalRuleDecision, Request } from "@flame/runtime-client/wire";

export type ApprovalRequest = Extract<Request, { kind: "approval" }>;
export type ApprovalDecision = ApprovalRuleDecision;

type WithoutRequest<T> = T extends { requestId: string } ? Omit<T, "requestId"> : never;

/** What a person answers. The request it is given to adds its own identity. */
export type AnswerContent = WithoutRequest<Answer>;
