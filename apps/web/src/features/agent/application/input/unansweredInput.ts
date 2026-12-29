import { mutationSettlementIsUnknown } from "@flame/runtime-client";
import { useMemo } from "react";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import type { AgentOpeningCommand } from "@/features/agent/application/runtimeGateway";

export interface UnansweredInput extends Pick<
  AgentOpeningCommand,
  "idempotencyKey" | "operation" | "receipt"
> {
  /** Sends it again, and resolves to what the Runtime would not take. */
  sendAgain(): Promise<DraftPart[]>;
}

const NONE: readonly UnansweredInput[] = [];

/** What an earlier window left without an answer, or what still has none after a second try. */
export function useUnansweredInput(): readonly UnansweredInput[] {
  const { view } = useAgentDependencies();
  const actions = view.useSessionActions();
  const commands = view.useOpeningCommands();
  return useMemo(() => {
    if (!actions || !commands.length) return NONE;
    return commands.map((command) => ({
      idempotencyKey: command.idempotencyKey,
      operation: command.operation,
      receipt: command.receipt,
      async sendAgain() {
        try {
          await actions.retryOpening(command);
          return [];
        } catch (error) {
          return mutationSettlementIsUnknown(error) ? [] : command.returnable;
        }
      },
    }));
  }, [actions, commands]);
}
