import { useEffect, useEffectEvent } from "react";
import {
  mutationSettlementIsUnknown,
  useContextState,
} from "@flame/component-sdk";
import type { MutationPromise } from "@flame/runtime-client";
import type { METHODS, MethodInputs, MethodOutputs } from "./methods.generated";
import type { Snapshot } from "./types";
import type { View } from "./useComputer";

type Methods = typeof METHODS;
type CommandMethod = {
  [M in keyof Methods]: Methods[M]["kind"] extends "command" ? M : never;
}[keyof Methods];

interface Sent<Output> {
  readonly command?: MutationPromise<Output>;
  readonly running: boolean;
  readonly output?: Output;
  readonly error?: unknown;
}

/**
 * One command of a part of the view, sent once at a time. An answer that got
 * lost is looked up again whenever the control has moved on, or on request.
 */
export function useCommand<M extends CommandMethod>(
  { context, operations }: Pick<View, "context" | "operations">,
  method: M,
  control: Snapshot | undefined,
) {
  type Output = MethodOutputs[M];
  const [sent, setSent] = useContextState<Sent<Output>>(context);
  const running = sent?.running ?? false;
  const unanswered =
    sent?.error !== undefined && mutationSettlementIsUnknown(sent.error);

  async function follow(issue: () => MutationPromise<Output>, error?: unknown) {
    let command: MutationPromise<Output> | undefined;
    try {
      command = issue();
      setSent({ command, running: true, error });
      setSent({ command, running: false, output: await command });
    } catch (cause) {
      setSent({ command, running: false, error: cause });
    }
  }

  function check() {
    const { command, error } = sent ?? {};
    if (command && unanswered && !running)
      void follow(() => command.retry(), error);
  }
  const lookAgain = useEffectEvent(check);
  useEffect(() => lookAgain(), [control]);

  return {
    running,
    output: sent?.output,
    error: sent?.error,
    /** It was sent, but whether it was carried out is unknown. */
    unanswered,
    check,
    send(input: MethodInputs[M]) {
      if (!running) void follow(() => operations.command(method, input));
    },
  };
}

export type Command = Pick<
  ReturnType<typeof useCommand>,
  "running" | "error" | "unanswered" | "check"
>;
