import {
  useEffect,
  useEffectEvent,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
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

type CommandMethod = (typeof METHODS)[
  "create" | "open" | "prompt" | "cancel" | "permission"];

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
  recovered?: (output: MethodOutputs[M], key: string) => void,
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
  const next = useRef<{ key: string; then(output: Output): void }>(undefined);
  const key = original?.idempotencyKey;
  const onRecovery = useEffectEvent((output: Output, key: string) => {
    if (next.current?.key === key) {
      next.current.then(output);
    } else {
      recovered?.(output, key);
    }
    next.current = undefined;
  });
  useEffect(() => {
    if (!key) return;
    return operations.observeRecovery(method, key, (result) => {
      if (result.type === "confirmed") onRecovery(result.output, key);
    });
  }, [operations, method, key]);

  async function follow(
    answer: Promise<Output>,
    then?: (output: Output) => void,
    onUnknown?: (key: string) => void,
  ) {
    setError(undefined);
    let output: Output;
    try {
      output = await answer;
    } catch (cause) {
      if (context.signal.aborted) return;
      setError(cause);
      const pending = author.originalCommand();
      if (pending?.state === "recoverable") {
        if (onUnknown) {
          onUnknown(pending.idempotencyKey);
        } else if (then) {
          next.current = { key: pending.idempotencyKey, then };
        }
      }
      return;
    }
    if (!context.signal.aborted) then?.(output);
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
    /** What comes `then` waits until the command is known to be carried out. */
    async send(
      input: MethodInputs[M],
      then?: (output: Output) => void,
      onUnknown?: (key: string) => void,
    ) {
      if (context.signal.aborted) return;
      const answer = author.submit(method, input);
      if (!answer) return;
      next.current = undefined;
      await follow(answer, then, onUnknown);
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
