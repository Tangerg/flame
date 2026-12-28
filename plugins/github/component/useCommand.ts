import { useMemo, useRef, useState, useSyncExternalStore } from "react";
import {
  mutationSettlementIsUnknown,
  useContextState,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import type { METHODS } from "./methods";
import type { Operations } from "./operations";

type CommandMethod = (typeof METHODS)["setLinks" | "update" | "publish"];

/**
 * One command on one piece of work, sent once at a time wherever that work is
 * shown. An answer that got lost has to be looked up before the next one is
 * sent.
 */
export function useCommand<M extends CommandMethod>(
  context: WorkbenchContext,
  operations: Operations,
  method: M,
  work: string,
  {
    settled,
    refused,
  }: {
    settled?(output: MethodOutputs[M]): void;
    refused?(error: unknown): void;
  },
) {
  type Output = MethodOutputs[M];
  const author = useMemo(() => operations.authoring(work), [operations, work]);
  useSyncExternalStore(author.subscribeCommands, author.commandsVersion);
  const original = context.signal.aborted
    ? undefined
    : author.originalCommand();
  const lost = original?.state === "recoverable" ? original : undefined;
  const [error, setError] = useContextState<unknown>(context);
  const [checking, setChecking] = useState(false);
  const unanswered = lost !== undefined || checking;
  const next = useRef<(output: Output) => void>(undefined);

  async function follow(
    answer: Promise<Output>,
    onUnknown?: (key: string) => void,
  ) {
    setError(undefined);
    try {
      const output = await answer;
      if (context.signal.aborted) return;
      settled?.(output);
      next.current?.(output);
      next.current = undefined;
    } catch (cause) {
      setError(cause);
      if (context.signal.aborted) return;
      refused?.(cause);
      const pending = onUnknown && author.originalCommand();
      if (pending?.state === "recoverable") onUnknown?.(pending.idempotencyKey);
    }
  }

  return {
    // An answer that was lost here may have been looked up elsewhere.
    error:
      !unanswered && mutationSettlementIsUnknown(error) ? undefined : error,
    /** No other command can be sent yet. */
    busy: original !== undefined || checking,
    idempotencyKey: original?.idempotencyKey,
    running: original?.state === "active" && !checking,
    unanswered,
    checking,
    /** What comes `then` waits until the command is known to be carried out. */
    async send(
      input: MethodInputs[M],
      then?: (output: Output) => void,
      onUnknown?: (key: string) => void,
    ) {
      if (context.signal.aborted) return;
      const answer = author.submit(method, input);
      if (!answer) return;
      next.current = then;
      await follow(answer, onUnknown);
    },
    async check() {
      if (!lost || checking) return;
      setChecking(true);
      await follow(lost.recover() as Promise<Output>);
      setChecking(false);
    },
    /** Whoever sent the last command has turned to something else. */
    leave() {
      next.current = undefined;
      if (!unanswered) setError(undefined);
    },
  };
}

export type Command = Omit<ReturnType<typeof useCommand>, "send">;
