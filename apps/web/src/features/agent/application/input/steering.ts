import type { InputBlock } from "@flame/runtime-client/wire";
import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { t } from "@/lib/i18n/index";
import { describeRpcError } from "@/lib/rpcErrors";

import {
  type AgentSteerSubmission,
  type AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";

import { steerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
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
    segmentId,
    input,
  }: {
    sessionId: string;
    runId: string;
    historyId: string;
    segmentId: string;
    input: InputBlock[];
  },
): Promise<AgentInputSettlement> | null {
  if (input.length === 0) return null;
  const owner = agentAccess.commands.current();
  const prepared = structuredClone(input);
  return owner
    .run(() => agentAccess.runtime.prepareSteer(sessionId, historyId, runId, prepared))
    .then(
      (open) => {
        owner.assertCurrent();
        const latest = agentAccess.view.getSession(sessionId)?.view;
        if (
          latest?.historyId !== historyId ||
          latest.runsById.get(runId)?.activeSegmentId !== segmentId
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
            describeRpcError(error) ?? t("session.error.steer"),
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
  for (const command of commands) {
    if (!owner.isCurrent()) return;
    observeSteer(agentAccess, owner, sessionId, command);
  }
}

type Steer =
  | AgentUnresolvedSteer
  | {
      runId: string;
      input: InputBlock[];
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
  if (!("submission" in steer) && localMessage()) return null;
  const prepared = structuredClone(steer.input);

  function clearProvisional() {
    const message = localMessage();
    if (!message?.steer?.delivery) return;
    if (message.runId === null && !message.steer.receipt) view.dropMessage(sessionId, localId);
    else view.projectSteerDelivery(sessionId, localId, { runId, delivery: undefined });
  }

  // Publishing a message can synchronously replace the owner. Register rollback and
  // receipt observation before a subscriber can see the pending input.
  const effect = owner.trackEffect(clearProvisional);

  function attempt(open: () => AgentSteerSubmission): Promise<AgentInputSettlement> {
    owner.assertCurrent();
    let retry = open;
    const recover = () => attempt(retry);
    const observation = owner.run(() => {
      const submission = open();
      retry = () => submission.retry();
      return submission;
    });
    const acceptance = observation.then(
      (result): AgentOpeningAcceptance => {
        const accepted: AgentOpeningAcceptance = {
          status: result.type,
          sessionId,
          runId,
          userItemId: result.userItemId,
        };
        if (!owner.isCurrent()) return accepted;
        effect.settle();
        if (result.type === "retired") {
          clearProvisional();
          if (!owner.isCurrent()) return accepted;
          view.appendRetiredSteer(sessionId, {
            runId,
            userItemId: result.userItemId,
            input: prepared,
          });
        } else {
          const messages = view.getSession(sessionId)?.view.messages;
          if (
            messages &&
            !messages.some((message) => message.id === localId || message.id === result.userItemId)
          ) {
            view.appendSteerInput(sessionId, result.userItemId, prepared, {
              runId,
              receipt: "accepted",
            });
          } else {
            view.reconcileMessageIdentity(sessionId, localId, result.userItemId, {
              runId,
              receipt: "accepted",
            });
          }
        }
        if (!owner.isCurrent()) return accepted;
        void view
          .getSession(sessionId)
          ?.synchronize?.("after-live")
          .catch((error: unknown) => {
            console.warn("[session] steer reconciliation failed:", sessionId, error);
          });
        return accepted;
      },
      (error: unknown) => {
        if (!owner.isCurrent()) throw error;
        if (runtime.isInputReceiptUnknown(error)) {
          owner.retainSteerRetry(localId, recover);
          view.projectSteerDelivery(sessionId, localId, { runId, delivery: "unknown" });
          const message = localMessage();
          if (owner.isCurrent() && message && steerInputFeedback(message) === "unknown")
            agentAccess.notifications.notify("info", t("agent.command.unknown"), {
              source: "session",
            });
        } else {
          effect.rollback();
          if (owner.isCurrent())
            agentAccess.notifications.notify(
              "error",
              describeRpcError(error) ?? t("session.error.steer"),
              { source: "session" },
            );
        }
        throw error;
      },
    );
    const result = settleAgentInput(acceptance, {
      key: () => idempotencyKey,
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
  owner.retainSteerRetry(localId, () => attempt(() => steer.retry()));
  view.appendSteerInput(sessionId, localId, prepared, { runId, delivery: "unknown" });
  return null;
}

export function retrySteerInput(agentAccess: AgentDependencies, messageId: string): boolean {
  return agentAccess.commands.current().retrySteer(messageId);
}
