import {
  mutationSettlementIsUnknown,
  RunHistoryRemovedError,
  type RunAdmission,
} from "@flame/runtime-client";
import { selectInputTarget } from "./inputTarget";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import type { AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
import { lostConnection } from "@/features/agent/application/acrossConnections";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import { t } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";

import type {
  AgentSteerSubmission,
  AgentUnresolvedSteer,
  RecordedRunCommand,
} from "@/features/agent/application/runtimeGateway";

import { steerMessageId } from "@/features/agent/application/view/optimisticMessageIdentity";
import { acceptedAgentInput, settleAgentInput, type AgentInputSettlement } from "./inputSubmission";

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
        ) {
          throw new Error("the running turn changed during preparation");
        }
        const submission = open();
        const settlement = observeSteer(agentAccess, owner, sessionId, {
          runId,
          historyId,
          input: prepared,
          submission,
        });
        if (!settlement) throw new Error("steering identity is already in use");
        return settlement;
      },
      (error: unknown) => {
        if (owner.isCurrent()) {
          agentAccess.notifications.notify(
            "error",
            rpcErrorText(t, error) ?? t("session.error.steer"),
            { source: "session" },
          );
        }
        throw error;
      },
    );
}

export function settleRecoveredSteer(
  { commands, view }: AgentDependencies,
  { idempotencyKey, admission, input }: Extract<RecordedRunCommand, { operation: "steer" }>,
): void {
  const settled = commands.current().settleSteer(steerMessageId(idempotencyKey), admission);
  if (!settled && admission.status === "retired") {
    const { sessionId, runId, userItemId } = admission;
    if (!userItemId) throw new Error("steer receipt omitted the input item");
    view.appendRetiredSteer(sessionId, { runId, userItemId, input });
  }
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
    if (view.getSession(sessionId)?.view.messages.some((message) => message.id === localId)) {
      view.projectSteerDelivery(sessionId, localId, { runId, delivery: "unknown" });
    } else {
      observeSteer(agentAccess, owner, sessionId, command);
    }
  }
}

type Steer =
  | AgentUnresolvedSteer
  | {
      historyId: string;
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
  const { runId, historyId } = steer;
  const { view } = agentAccess;
  const { idempotencyKey } = "submission" in steer ? steer.submission : steer;
  const localId = steerMessageId(idempotencyKey);
  const localMessage = () =>
    view.getSession(sessionId)?.view.messages.find((message) => message.id === localId);
  const prepared = structuredClone(steer.input);
  // What the Runtime says in the end, over whichever connection.
  const answer = Promise.withResolvers<RunAdmission>();
  void answer.promise.catch(() => {});

  function clearProvisional() {
    const message = localMessage();
    if (!message?.steer?.delivery) return;
    if (message.runId === null && !message.steer.receipt) {
      view.dropMessage(sessionId, localId);
    } else {
      view.projectSteerDelivery(sessionId, localId, { runId, delivery: undefined });
    }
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

  function settle(admission: RunAdmission): RunAdmission {
    const { userItemId } = admission;
    if (!userItemId) throw new Error("steer receipt omitted the input item");
    answer.resolve(admission);
    if (!owner.isCurrent()) return admission;
    effect.settle();
    if (admission.status === "retired") {
      view.dropMessage(sessionId, localId);
      view.appendRetiredSteer(sessionId, { runId, userItemId, input: prepared });
      return admission;
    }
    const current = view.getSession(sessionId)?.view;
    if (current?.session?.historyId !== admission.historyId) {
      view.dropMessage(sessionId, localId);
      return admission;
    }
    const received = { runId, receipt: "accepted" as const };
    if (!current.messages.some(({ id }) => id === localId || id === userItemId)) {
      view.appendSteerInput(sessionId, userItemId, prepared, received);
    } else {
      view.reconcileMessageIdentity(sessionId, localId, userItemId, received);
    }
    return admission;
  }

  function attempt(open: () => AgentSteerSubmission): Promise<AgentInputSettlement> {
    owner.assertCurrent();
    const connection = agentAccess.connection;
    const generation = connection.connectionGeneration();
    // Waiting belongs to this view. The original input keeps its answer after the view retires.
    const acceptance = owner.run(() => {
      const submission = open();
      return submission.then(
        ({ userItemId }) => {
          const accepted = settle({ status: "accepted", sessionId, historyId, runId, userItemId });
          if (owner.isCurrent()) synchronize();
          return accepted;
        },
        (error: unknown) => {
          if (error instanceof RunHistoryRemovedError) return settle(error.admission);
          if (mutationSettlementIsUnknown(error)) {
            if (owner.isCurrent()) {
              owner.retainSteer(localId, {
                sentHere: "submission" in steer,
                retry: () => attempt(() => submission.retry()),
                settle,
              });
              if (!generation || !lostConnection(connection, generation, error)) synchronize();
            }
          } else {
            answer.reject(error);
            effect.rollback();
            if (owner.isCurrent()) {
              agentAccess.notifications.notify(
                "error",
                rpcErrorText(t, error) ?? t("session.error.steer"),
                { source: "session" },
              );
            }
          }
          throw error;
        },
      );
    });
    const result = settleAgentInput(acceptance, {
      sent: () => ({ idempotencyKey, answered: answer.promise }),
      recover: () => owner.retrySteer(localId) ?? answer.promise.then(acceptedAgentInput),
    });
    if (owner.isCurrent()) {
      if (localMessage()) {
        view.projectSteerDelivery(sessionId, localId, { runId, delivery: "pending" });
      } else {
        view.appendSteerInput(sessionId, localId, prepared, { runId, delivery: "pending" });
      }
    }
    return result;
  }

  if ("submission" in steer) return attempt(() => steer.submission);
  owner.retainSteer(localId, {
    sentHere: false,
    retry: () => attempt(() => steer.retry()),
    settle,
  });
  view.appendSteerInput(sessionId, localId, prepared, { runId, delivery: "unknown" });
  return null;
}

export function retrySteerInput(agentAccess: AgentDependencies, messageId: string): boolean {
  return agentAccess.commands.current().retrySteer(messageId) !== undefined;
}
