import type { Request } from "@flame/runtime-client/wire";

export type ApprovalRequest = Extract<Request, { kind: "approval" }>;
export type ApprovalDecision = Extract<
  ApprovalRequest["options"]["allowed"][number],
  "allow" | "deny"
>;
