import type { DraftPart } from "@/features/agent/public/contentBlock";
import {
  type CapturedInteraction,
  type ComponentContext,
  type InteractionSubmission,
  type InteractionInput,
} from "@flame/component-sdk";
import { asSessionId, type FlameClient } from "@flame/runtime-client";
import { parseJSON } from "@frame/sdk/json";
import { type AgentInputSettlement } from "@/features/agent/public/input";

export type SubmitCapturedAgentInput = (
  sessionId: string,
  input: DraftPart[],
  signal: AbortSignal,
) => Promise<AgentInputSettlement>;

type IdleInteraction = { type: "idle" };
type AwaitingInteraction = {
  type: "awaiting";
  command: Extract<AgentInputSettlement, { status: "unknown" }>;
};
type InteractionState = IdleInteraction | AwaitingInteraction | { type: "observing" };

const IDLE_INTERACTION: IdleInteraction = { type: "idle" };

export function captureInteraction(
  runtime: FlameClient,
  submitInput: SubmitCapturedAgentInput,
  source: Readonly<{
    sessionId: string;
    historyId: string;
    runId: string;
    itemId: string;
    blockId?: string;
  }>,
  signal: AbortSignal,
  track: ComponentContext["track"],
): CapturedInteraction {
  const captured = Object.freeze({ ...source });
  let state: InteractionState = IDLE_INTERACTION;

  function project(result: AgentInputSettlement): InteractionSubmission {
    if (result.status !== "unknown") {
      state = IDLE_INTERACTION;
      return Object.freeze({ ...result });
    }
    state = { type: "awaiting", command: result };
    const idempotencyKey = result.idempotencyKey;
    return Object.freeze({
      status: "unknown",
      idempotencyKey,
      recover(): Promise<InteractionSubmission> {
        signal.throwIfAborted();
        const pending = state;
        if (pending.type !== "awaiting" || pending.command.idempotencyKey !== idempotencyKey)
          throw new Error("interaction no longer awaits this command");
        return observe(() => pending.command.recover(), pending);
      },
    });
  }

  async function observe(
    perform: () => Promise<AgentInputSettlement>,
    previous: IdleInteraction | AwaitingInteraction,
  ): Promise<InteractionSubmission> {
    state = { type: "observing" };
    try {
      return await track(async () => project(await perform()));
    } catch (error) {
      state = previous;
      throw error;
    }
  }

  return Object.freeze({
    source: captured,
    submit(input: InteractionInput): Promise<InteractionSubmission> {
      signal.throwIfAborted();
      if (state.type === "observing") throw new Error("interaction is already being submitted");
      if (state.type === "awaiting")
        throw new Error("recover the original interaction before submitting again");
      if (!input.action.trim()) throw new Error("interaction action is empty");
      parseJSON(input.payloadJSON);
      // Keep the user's exact JSON source, including numeric lexemes. This is an
      // ordinary input, not a command name or a new persisted transcript field.
      const prepared: DraftPart[] = [
        {
          kind: "text",
          text: [
            `Action: ${JSON.stringify(input.action)}`,
            "Form payload (JSON):",
            input.payloadJSON,
            "",
            captured.blockId ? "Assistant block interaction" : "Tool result interaction",
            `Source Run: ${JSON.stringify(captured.runId)}`,
            `Source Item: ${JSON.stringify(captured.itemId)}`,
            ...(captured.blockId ? [`Source block: ${JSON.stringify(captured.blockId)}`] : []),
          ].join("\n"),
        },
      ];
      return observe(async () => {
        const session = await runtime.sessions.get(asSessionId(captured.sessionId), signal);
        if (session.card.session.historyId !== captured.historyId)
          throw new Error("interaction history changed");
        const item = await runtime.items.get(
          {
            sessionId: captured.sessionId,
            historyId: captured.historyId,
            itemId: captured.itemId,
          },
          signal,
        );
        if (
          item.runId !== captured.runId ||
          item.state !== "settled" ||
          item.kind !== (captured.blockId ? "assistant" : "tool")
        )
          throw new Error("interaction source changed");
        signal.throwIfAborted();
        return submitInput(captured.sessionId, prepared, signal);
      }, IDLE_INTERACTION);
    },
  });
}
