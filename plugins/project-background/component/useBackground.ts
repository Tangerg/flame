import { useState } from "react";
import {
  isErrorType,
  mutationSettlementIsUnknown,
  useContextState,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { PageDirection } from "@flame/ui";
import type { MutationPromise } from "@flame/runtime-client";
import type { BackgroundPolicy } from "@flame/runtime-client/wire";

/** The last change of the policy, until it has worked. */
interface Sent {
  phase: "running" | "refused" | "unanswered" | "checking";
  error?: unknown;
  /** Asks the Runtime what became of the change. */
  check?(): void;
}

export function useBackground(context: WorkbenchContext, projectId: string) {
  const { runtime, signal, track } = context;
  const [cursors, setCursors] = useState<readonly string[]>([]);
  const cursor = cursors.at(-1);
  const reading = useRuntimeSnapshot(
    context,
    [{ name: "background", projectId }],
    async (signal) => ({
      cursor,
      ...(await runtime.projects.background({ projectId, cursor }, signal)),
    }),
    { subject: projectId, refreshOn: cursor },
  );
  const background = reading.value;
  const [sent, setSent] = useContextState<Sent>(context);
  const unanswered = sent?.phase === "unanswered" || sent?.phase === "checking";

  const settle = async (
    answer: MutationPromise<BackgroundPolicy>,
    reply: Promise<BackgroundPolicy>,
    then: (() => void) | undefined,
  ) => {
    try {
      await reply;
    } catch (cause) {
      const error: unknown = cause;
      const check = () => {
        setSent({ phase: "checking", error, check });
        void settle(
          answer,
          track(() => answer.retry({ signal })),
          then,
        );
      };
      setSent({
        phase: mutationSettlementIsUnknown(error) ? "unanswered" : "refused",
        error,
        check,
      });
      if (isErrorType(error, "version_conflict")) reading.reload();
      return;
    }
    if (signal.aborted) return;
    setSent(undefined);
    then?.();
  };

  // The page on screen may still be the one before.
  const isTurned = background !== undefined && background.cursor === cursor;
  const older = isTurned ? background.recent.next : undefined;
  return {
    reading,
    background,
    sent,
    /** No other change can be sent yet. */
    busy: unanswered || sent?.phase === "running",
    unanswered,
    /** What comes `then` waits until the change is known to be saved. */
    async change(
      policy: BackgroundPolicy,
      change: Partial<BackgroundPolicy>,
      then?: () => void,
    ) {
      setSent({ phase: "running" });
      const answer = track(() =>
        runtime.projects.setBackground({
          projectId,
          policy: { ...policy, ...change },
        }),
      );
      await settle(answer, answer, then);
    },
    /** Whoever sent the last change has turned to something else. */
    leave() {
      setSent((current) =>
        current?.phase === "refused" ? undefined : current,
      );
    },
    pages: {
      previous: cursors.length > 0,
      next: older !== undefined,
      loading: !isTurned,
      onMove: (to: PageDirection) =>
        setCursors((cursors) =>
          to === "previous"
            ? cursors.slice(0, -1)
            : older === undefined
              ? cursors
              : [...cursors, older],
        ),
    },
  };
}

export type BackgroundState = ReturnType<typeof useBackground>;
