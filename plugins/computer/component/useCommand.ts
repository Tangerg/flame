import { useEffect, useEffectEvent } from "react";
import {
  mutationSettlementIsUnknown,
  useContextState,
} from "@flame/component-sdk";
import {
  MutationLookupError,
  type MutationPromise,
} from "@flame/runtime-client";
import { METHODS } from "../contracts/methods";
import type {
  METHODS as Descriptor,
  MethodInputs,
  MethodOutputs,
} from "./methods.generated";
import type { Snapshot } from "./types";
import type { View } from "./useComputer";

type Methods = typeof Descriptor;
type CommandMethod = {
  [M in keyof Methods]: Methods[M]["kind"] extends "command" ? M : never;
}[keyof Methods];

interface Sent<Output> {
  readonly sessionId?: string;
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
  const sessionId = control?.session?.id;
  const running = sent?.running ?? false;
  const unanswered = !!sent?.command && mutationSettlementIsUnknown(sent.error);
  const submitting = running && !unanswered;
  const blocked = running || (unanswered && method !== METHODS.close);

  const starting =
    method === METHODS.open &&
    (control?.session?.state === "opening" ||
      control?.session?.reason === "startup");
  if (sent && sent.sessionId !== sessionId && !starting) setSent(undefined);

  function follow(
    issue: () => MutationPromise<Output>,
    previous?: Sent<Output>,
  ) {
    const owner = previous ? previous.sessionId : sessionId;
    let command: MutationPromise<Output>;
    try {
      command = issue();
    } catch (cause) {
      const error = previous ? new MutationLookupError(cause) : cause;
      setSent({
        sessionId: owner,
        command: previous?.command,
        running: false,
        error,
      });
      return;
    }
    setSent({
      sessionId: owner,
      command,
      running: true,
      error: previous?.error,
    });
    function finish(result: Pick<Sent<Output>, "output" | "error">) {
      setSent((active) =>
        active?.command === command
          ? { sessionId: owner, command, running: false, ...result }
          : active,
      );
    }
    void command.then(
      (output) => finish({ output }),
      (error: unknown) => finish({ error }),
    );
  }

  function check() {
    const command = sent?.command;
    if (command && unanswered && !running) follow(() => command.retry(), sent);
  }
  const lookAgain = useEffectEvent(check);
  useEffect(() => lookAgain(), [control]);

  return {
    running,
    submitting,
    blocked,
    output: sent?.output,
    error: sent?.error,
    /** It was sent, but whether it was carried out is unknown. */
    unanswered,
    check,
    send(input: MethodInputs[M]) {
      if (!blocked) follow(() => operations.command(method, input));
    },
  };
}

export type Command = Pick<
  ReturnType<typeof useCommand>,
  "running" | "blocked" | "submitting" | "error" | "unanswered" | "check"
>;
