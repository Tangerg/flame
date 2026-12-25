import { useMemo, useRef, useState, useSyncExternalStore } from "react";
import {
  mutationSettlementIsUnknown,
  useContextState,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { MethodInputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "./methods";
import type { Input, Operations, Output } from "./operations";

type Methods = typeof METHODS;
type Command =
  | "importText"
  | "importPDF"
  | "correctPage"
  | "reindex"
  | "move"
  | "remove"
  | "acceptClaim"
  | "acceptWork";

/**
 * The commands of one project, sent one at a time. An answer that got lost has to
 * be looked up before the next one is sent.
 */
export function useCommand(
  context: WorkbenchContext,
  operations: Operations,
  projectId: string,
) {
  const author = useMemo(
    () => operations.authoring(`research/${projectId}`),
    [operations, projectId],
  );
  useSyncExternalStore(author.subscribeCommands, author.commandsVersion);
  const original = context.signal.aborted
    ? undefined
    : author.originalCommand();
  const lost = original?.state === "recoverable" ? original : undefined;
  const [error, setError] = useContextState<unknown>(context);
  const [checking, setChecking] = useState(false);
  const unanswered = lost !== undefined || checking;
  const next = useRef<(output: never, isAwaited: boolean) => void>(undefined);
  const isAwaited = useRef(false);

  async function follow(answer: PromiseLike<unknown>) {
    setError(undefined);
    try {
      const output = await answer;
      if (context.signal.aborted) return;
      const then = next.current;
      next.current = undefined;
      then?.(output as never, isAwaited.current);
      return output;
    } catch (cause) {
      setError(cause);
    }
  }

  /** What was refused is no longer what is asked for. */
  function dismiss() {
    if (!unanswered) setError(undefined);
  }

  return {
    // An answer that was lost here may have been looked up elsewhere.
    error:
      !unanswered && mutationSettlementIsUnknown(error) ? undefined : error,
    /** No other command can be sent yet. */
    busy: original !== undefined || checking,
    running: original?.state === "active" && !checking,
    unanswered,
    checking,
    /**
     * What comes `then` waits until the command is known to be carried out, and
     * is told whether its sender still waits for it.
     */
    async send<M extends Command>(
      method: M,
      input: Input<M>,
      then?: (output: Output<M>, isAwaited: boolean) => void,
    ) {
      if (context.signal.aborted) return;
      const answer = author.submit(
        METHODS[method],
        input as MethodInputs[Methods[M]],
      );
      if (!answer) return;
      next.current = then;
      isAwaited.current = true;
      return (await follow(answer)) as Output<M> | undefined;
    },
    async check() {
      if (!lost || checking) return;
      setChecking(true);
      await follow(lost.recover());
      setChecking(false);
    },
    dismiss,
    /** Whoever sent the last command has turned to something else. */
    leave() {
      isAwaited.current = false;
      dismiss();
    },
  };
}

export type CommandState = ReturnType<typeof useCommand>;
