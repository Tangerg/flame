export type InputTarget =
  | { kind: "blocked"; reason?: string }
  | { kind: "start"; historyId: string; condition: string }
  | { kind: "steer"; historyId: string; condition: string; runId: string };

export interface AgentOpeningAcceptance {
  readonly status: "accepted" | "retired";
  readonly sessionId: string;
  readonly runId: string;
  readonly userItemId?: string;
}

export type AgentInputSettlement =
  | {
      readonly status: "accepted";
      readonly sessionId: string;
      readonly runId: string;
      readonly userItemId: string;
    }
  | {
      readonly status: "retired";
      readonly sessionId: string;
      readonly runId: string;
      readonly userItemId?: string;
    }
  | {
      readonly status: "unknown";
      readonly idempotencyKey: string;
      /**
       * What the Runtime says in the end. Input goes on by itself with the next connection, and
       * rejects here only once it was turned down.
       */
      readonly answered: Promise<AgentOpeningAcceptance>;
      /** Asks again at once. */
      recover(): Promise<AgentInputSettlement>;
    };

export function acceptedAgentInput(result: AgentOpeningAcceptance): AgentInputSettlement {
  if (result.status === "retired") return { ...result, status: "retired" };
  if (!result.userItemId) throw new Error("accepted input omitted its user item identity");
  return { ...result, status: "accepted", userItemId: result.userItemId };
}

export interface SentInput {
  readonly idempotencyKey: string;
  readonly answered: Promise<AgentOpeningAcceptance>;
}

export function settleAgentInput(
  operation: Promise<AgentOpeningAcceptance>,
  original: {
    /** Undefined while the input has not left this window. */
    sent(): SentInput | undefined;
    isUnknown(error: unknown): boolean;
    recover(): Promise<AgentInputSettlement>;
  },
): Promise<AgentInputSettlement> {
  const settlement = operation.then(acceptedAgentInput, (error: unknown): AgentInputSettlement => {
    const sent = original.sent();
    if (!sent || !original.isUnknown(error)) throw error;
    const { idempotencyKey, answered } = sent;
    return { status: "unknown", idempotencyKey, answered, recover: original.recover };
  });
  // Retry affordances may leave receipt observation to the Agent command owner.
  void settlement.catch(() => {});
  return settlement;
}
