import type {
  CapturedInteraction,
  InteractionInput,
  InteractionResolution,
  InteractionSubmission,
} from "@flame/component-sdk";

export function reportInteraction(
  blockId: string,
  mode: string | null,
  signal: AbortSignal,
  onAccept: (input: InteractionInput) => void,
): CapturedInteraction {
  const listeners = new Set<(resolution?: InteractionResolution) => void>();
  let pending: ReturnType<CapturedInteraction["pending"]>;
  function publish(value: typeof pending, resolution?: InteractionResolution) {
    pending = value;
    for (const notify of listeners) {
      notify(resolution);
    }
  }
  return {
    source: { runId: "original-run", itemId: "original-item", blockId },
    pending: () => pending,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    async submit(input) {
      if (pending) throw new Error("Submitted twice while awaiting a receipt");
      function accept(background = false): InteractionSubmission {
        onAccept(input);
        publish(undefined, background ? { status: "accepted" } : undefined);
        return {
          status: "accepted",
          sessionId: "original-session",
          runId: "followup-run",
          userItemId: "followup-item",
        };
      }
      if (mode !== "lost" && mode !== "reconnect") return accept();
      let checked = false;
      const receipt: InteractionSubmission = {
        status: "unknown",
        idempotencyKey: "delivery",
        async recover() {
          if (pending !== receipt) throw new Error("Checked a stale receipt");
          publish({ status: "observing" });
          await new Promise((resolve) => window.setTimeout(resolve, 850));
          if (checked || mode === "reconnect") return accept();
          checked = true;
          publish(receipt);
          return receipt;
        },
      };
      publish(receipt);
      if (mode === "reconnect") {
        window.setTimeout(() => {
          if (!signal.aborted && pending === receipt) accept(true);
        }, 5000);
      }
      return receipt;
    },
  };
}
