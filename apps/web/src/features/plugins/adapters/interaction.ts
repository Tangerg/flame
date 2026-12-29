import type { DraftPart } from "@/features/agent/public/contentBlock";
import type {
  CapturedInteraction,
  ComponentContext,
  InteractionResolution,
  InteractionSubmission,
  InteractionInput,
} from "@flame/component-sdk";
import { asSessionId, type FlameClient } from "@flame/runtime-client";
import { interactionText } from "@/features/agent/public/interactionInput";
import type { AgentInputSettlement } from "@/features/agent/public/input";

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

// Virtualized assistant blocks lose their mount, not their original Agent
// command. Only the Agent's unresolved receipt may outlive the capture.
class InputReceipt extends EventTarget {
  state: InteractionState = IDLE_INTERACTION;

  publish(state: InteractionState, resolution?: InteractionResolution) {
    this.state = state;
    this.dispatchEvent(new CustomEvent("change", { detail: resolution }));
  }
}

const receipts = new WeakMap<FlameClient, WeakMap<object, InputReceipt>>();

function inputReceipt(runtime: FlameClient, identity?: object) {
  if (!identity) return new InputReceipt();
  let blocks = receipts.get(runtime);
  if (!blocks) {
    blocks = new WeakMap();
    receipts.set(runtime, blocks);
  }
  let receipt = blocks.get(identity);
  if (!receipt) {
    receipt = new InputReceipt();
    blocks.set(identity, receipt);
  }
  return receipt;
}

export function captureInteraction(
  runtime: FlameClient,
  submitInput: SubmitCapturedAgentInput,
  source: Readonly<{
    sessionId: string;
    historyId: string;
    runId: string;
    itemId: string;
    block?: { id: string; identity: object };
  }>,
  signal: AbortSignal,
  track: ComponentContext["track"],
): CapturedInteraction {
  const { block, ...origin } = source;
  const captured = Object.freeze({ ...origin, blockId: block?.id });
  const receipt = inputReceipt(runtime, block?.identity);

  function unknown(command: AwaitingInteraction["command"]) {
    const { idempotencyKey } = command;
    return Object.freeze({
      status: "unknown" as const,
      idempotencyKey,
      recover(): Promise<InteractionSubmission> {
        signal.throwIfAborted();
        const pending = receipt.state;
        if (pending.type !== "awaiting" || pending.command !== command) {
          throw new Error("interaction no longer awaits this command");
        }
        return observe(() => command.recover(), pending);
      },
    });
  }

  async function observe(
    perform: () => Promise<AgentInputSettlement>,
    previous: IdleInteraction | AwaitingInteraction,
  ): Promise<InteractionSubmission> {
    receipt.publish({ type: "observing" });
    let result: AgentInputSettlement;
    try {
      result = await track(perform);
    } catch (error) {
      receipt.publish(previous);
      throw error;
    }
    if (result.status === "unknown") {
      const awaiting: AwaitingInteraction = { type: "awaiting", command: result };
      receipt.publish(awaiting);
      const settled = (resolution: InteractionResolution) => {
        if (receipt.state === awaiting) receipt.publish(IDLE_INTERACTION, resolution);
      };
      void result.answered.then(
        ({ status }) => settled({ status }),
        (error: unknown) => settled({ status: "failed", error }),
      );
      return unknown(result);
    }
    receipt.publish(IDLE_INTERACTION);
    return Object.freeze({ ...result });
  }

  return Object.freeze({
    source: captured,
    pending() {
      signal.throwIfAborted();
      const { state } = receipt;
      if (state.type === "observing") return { status: "observing" as const };
      if (state.type === "awaiting") return unknown(state.command);
    },
    subscribe(listener: (resolution?: InteractionResolution) => void) {
      signal.throwIfAborted();
      const notify = (event: Event) =>
        listener(event instanceof CustomEvent ? (event.detail ?? undefined) : undefined);
      receipt.addEventListener("change", notify, { signal });
      return () => receipt.removeEventListener("change", notify);
    },
    submit(input: InteractionInput): Promise<InteractionSubmission> {
      signal.throwIfAborted();
      if (receipt.state.type === "observing") {
        throw new Error("interaction is already being submitted");
      }
      if (receipt.state.type === "awaiting") {
        throw new Error("recover the original interaction before submitting again");
      }
      const prepared: DraftPart[] = [{ kind: "text", text: interactionText(input, captured) }];
      return observe(async () => {
        const session = await runtime.sessions.get(asSessionId(captured.sessionId), signal);
        if (session.card.session.historyId !== captured.historyId) {
          throw new Error("interaction history changed");
        }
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
        ) {
          throw new Error("interaction source changed");
        }
        signal.throwIfAborted();
        return submitInput(captured.sessionId, prepared, signal);
      }, IDLE_INTERACTION);
    },
  });
}
