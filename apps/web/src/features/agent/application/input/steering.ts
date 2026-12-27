import { selectInputTarget } from "./inputTarget";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
import { lostConnection } from "@/features/agent/application/acrossConnections";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { t } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";

import {
  type AgentSteerSubmission,
  type AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";

import { steerMessageId } from "@/features/agent/application/view/optimisticMessageIdentity";
import {
  settleAgentInput,
  type AgentInputSettlement,
  type AgentOpeningAcceptance,
} from "@/features/agent/application/input/inputSubmission";

export function steerRunningTurn(
  agentAccess: AgentDependencies,
  {
    sessionId,
    runId,
    historyId,
    condition,
    input,
  }: {
    sessionId: string;
    runId: string;
    historyId: string;
    condition: string;
    input: DraftPart[];
  },
): Promise<AgentInputSettlement> | null {
  if (input.length === 0) return null;
  const owner = agentAccess.commands.current();
  const prepared = structuredClone(input);
  return owner
    .run(() => agentAccess.runtime.prepareSteer(sessionId, historyId, runId, prepared, condition))
    .then(
      (open) => {
        owner.assertCurrent();
        const latest = selectInputTarget(agentAccess.view.getSession(sessionId));
        if (
          latest.kind !== "steer" ||
          latest.historyId !== historyId ||
          latest.runId !== runId ||
          latest.condition !== condition ||
          owner.isEditingSession(sessionId)
        )
          throw new Error("the running turn changed during preparation");
        const submission = open();
        const settlement = observeSteer(agentAccess, owner, sessionId, {
          runId,
          input: prepared,
          submission,
        });
        if (!settlement) throw new Error("steering identity is already in use");
        return settlement;
      },
      (error: unknown) => {
        if (owner.isCurrent())
          agentAccess.notifications.notify(
            "error",
            rpcErrorText(error) ?? t("session.error.steer"),
            { source: "session" },
          );
        throw error;
      },
    );
}

export function restoreUnresolvedSteers(
  agentAccess: AgentDependencies,
  sessionId: string,
  commands: AgentUnresolvedSteer[],
): void {
  const owner = agentAccess.commands.current();
  const { view } = agentAccess;
  for (const command of commands) {
    if (!owner.isCurrent()) return;
    const { idempotencyKey, runId } = command;
    const localId = steerMessageId(idempotencyKey);
    if (view.getSession(sessionId)?.view.messages.some((message) => message.id === localId))
      view.projectSteerDelivery(sessionId, localId, { runId, delivery: "unknown" });
    else observeSteer(agentAccess, owner, sessionId, command);
  }
}

type Steer =
  | AgentUnresolvedSteer
  | {
      runId: string;
      input: DraftPart[];
      submission: AgentSteerSubmission;
    };

function observeSteer(
  agentAccess: AgentDependencies,
  owner: AgentCommandOwner,
  sessionId: string,
  steer: Steer,
): Promise<AgentInputSettlement> | null {
  const { runId } = steer;
  const { runtime, view } = agentAccess;
  const { idempotencyKey } = "submission" in steer ? steer.submission : steer;
  const localId = steerMessageId(idempotencyKey);
  const localMessage = () =>
    view.getSession(sessionId)?.view.messages.find((message) => message.id === localId);
  const prepared = structuredClone(steer.input);
  // What the Runtime says in the end, over whichever connection.
  const answer = Promise.withResolvers<AgentOpeningAcceptance>();
  void answer.promise.catch(() => {});

  function clearProvisional() {
    const message = localMessage();
    if (!message?.steer?.delivery) return;
    if (message.runId === null && !message.steer.receipt) view.dropMessage(sessionId, localId);
    else view.projectSteerDelivery(sessionId, localId, { runId, delivery: undefined });
  }

  function synchronize() {
    void view
      .getSession(sessionId)
      ?.synchronize?.("after-live")
      .catch((error: unknown) => {
        console.warn("[session] steer reconciliation failed:", sessionId, error);
      });
  }

  // Publishing a message can synchronously replace the owner. Register rollback and
  // receipt observation before a subscriber can see the pending input.
  const effect = owner.trackEffect(clearProvisional);

  function accept(userItemId: string): AgentOpeningAcceptance {
    const accepted: AgentOpeningAcceptance = { status: "accepted", sessionId, runId, userItemId };
    answer.resolve(accepted);
    if (!owner.isCurrent()) return accepted;
    effect.settle();
    const received = { runId, receipt: "accepted" as const };
    const messages = view.getSession(sessionId)?.view.messages;
    if (messages && !messages.some(({ id }) => id === localId || id === userItemId))
      view.appendSteerInput(sessionId, userItemId, prepared, received);
    else view.reconcileMessageIdentity(sessionId, localId, userItemId, received);
    return accepted;
  }

  function attempt(open: () => AgentSteerSubmission): Promise<AgentInputSettlement> {
    owner.assertCurrent();
    let retry = open;
    const recover = () => attempt(retry);
    const connection = agentAccess.connection;
    const generation = connection.connectionGeneration();
    const observation = owner.run(() => {
      const submission = open();
      retry = () => submission.retry();
      return submission;
    });
    const acceptance = observation.then(
      ({ userItemId }) => {
        const accepted = accept(userItemId);
        if (owner.isCurrent()) synchronize();
        return accepted;
      },
      (error: unknown) => {
        if (!owner.isCurrent()) throw error;
        if (runtime.isInputReceiptUnknown(error)) {
          owner.retainSteer(localId, { sentHere: "submission" in steer, retry: recover, accept });
          if (!generation || !lostConnection(connection, generation, error)) synchronize();
        } else {
          effect.rollback();
          answer.reject(error);
          if (owner.isCurrent())
            agentAccess.notifications.notify(
              "error",
              rpcErrorText(error) ?? t("session.error.steer"),
              { source: "session" },
            );
        }
        throw error;
      },
    );
    const result = settleAgentInput(acceptance, {
      sent: () => ({ idempotencyKey, answered: answer.promise }),
      isUnknown: (error) => runtime.isInputReceiptUnknown(error),
      recover,
    });
    if (owner.isCurrent()) {
      if (localMessage())
        view.projectSteerDelivery(sessionId, localId, { runId, delivery: "pending" });
      else view.appendSteerInput(sessionId, localId, prepared, { runId, delivery: "pending" });
    }
    return result;
  }

  if ("submission" in steer) return attempt(() => steer.submission);
  owner.retainSteer(localId, {
    sentHere: false,
    retry: () => attempt(() => steer.retry()),
    accept,
  });
  view.appendSteerInput(sessionId, localId, prepared, { runId, delivery: "unknown" });
  return null;
}

export function retrySteerInput(agentAccess: AgentDependencies, messageId: string): boolean {
  return agentAccess.commands.current().retrySteer(messageId);
}
