import { recordSessionEvent } from "@/lib/metrics";

import { SessionPreviews } from "./sessionPreviews";
import type { SessionView, Started, RespondRunRequest } from "@flame/runtime-client";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type AgentStoreOwner } from "@/features/agent/adapters/agentStore";
import { type FlameClient } from "@flame/runtime-client";
import { t } from "@/lib/i18n/index";
import { type RuntimeRunOpenings, type RunStartRecovery } from "./runtimeRunOpenings";
import { type AgentRunStartOptions } from "@/features/agent/public/runOptions";
import { applySessionChange, isErrorType, RpcConnectionError } from "@flame/runtime-client";
import { queryClient } from "@/lib/queryClient";
import {
  settleAgentInput,
  type AgentInputSettlement,
  type AgentOpeningAcceptance,
} from "@/features/agent/application/input/inputSubmission";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";
import { refreshAgentSessionProjection } from "@/features/agent/application/session/refreshSessionProjection";
import { createOptimisticUserMessage } from "@/features/agent/adapters/optimisticUserMessage";
import { createRunOpeningController } from "@/features/agent/adapters/runOpeningController";
import { agentProblemFromRpcFailure } from "@/features/agent/adapters/rpcProblem";
import { createSessionProjectionSynchronization } from "@/features/agent/application/session/sessionProjectionSynchronization";
import { createRunCancellationController } from "@/features/agent/adapters/runCancellationController";
import { isRuntimeAuthenticationFailure } from "@/features/connection/public/serviceStatus";

export interface AgentSessionDependencies {
  agentAccess: AgentDependencies;
  projection: AgentStoreOwner;
  runOpenings: RuntimeRunOpenings;
}

export function bindAgentSession(
  { agentAccess, projection, runOpenings }: AgentSessionDependencies,
  client: () => FlameClient,
  sessionId: string,
  reportConnectionLoss: () => void,
): () => void {
  const store = projection.store.getState;
  store().ensureSession(sessionId);

  let observation: AbortController | null = null;
  let disposed = false;
  function commandsReady() {
    return store().sessions[sessionId]?.send === send;
  }

  function publishActions(ready: boolean) {
    const entry = store().sessions[sessionId];
    if (!entry || (!ready && entry.send !== send)) return;
    store().setSend(sessionId, ready ? send : null);
    store().setStop(sessionId, ready ? stop : null);
    store().setRespond(sessionId, ready ? respond : null);
  }

  const reportSynchronizationFailure = (error: unknown) => {
    if (error instanceof RpcConnectionError || isRuntimeAuthenticationFailure(error)) {
      reportConnectionLoss();
      return;
    }
    agentAccess.notifications.notify("error", t("agent.synchronizationIncomplete"), {
      source: "session",
    });
  };

  let openingWatch: Promise<boolean> | undefined;
  let observed: SessionView | undefined;
  let needsSnapshot = false;
  const projectionSynchronization = createSessionProjectionSynchronization({
    async synchronize(signal) {
      try {
        const cursor = await refreshAgentSessionProjection(agentAccess, sessionId, {
          signal,
          baseline: needsSnapshot ? undefined : observed,
          canCommit: () => !signal.aborted && !disposed,
        });
        if (disposed || signal.aborted || !cursor) return false;
        // Receipt recovery or a racing detail read can advance past queued
        // events. Resume incremental projection only at a shared position.
        needsSnapshot = observed?.cursor !== cursor;
        publishActions(true);
        return true;
      } catch (error) {
        if (!signal.aborted && !disposed) reportSynchronizationFailure(error);
        return false;
      }
    },
  });
  const project = () => {
    if (!observation || disposed) return Promise.resolve(false);
    publishActions(false);
    return projectionSynchronization.request();
  };
  const refresh = () => {
    if (openingWatch) return openingWatch;
    needsSnapshot = true;
    return project();
  };
  const stopObservation = () => {
    observation?.abort();
    observation = null;
    openingWatch = undefined;
    observed = undefined;
    needsSnapshot = false;
    publishActions(false);
    store().setPreviews(sessionId, []);
    projectionSynchronization.retire();
  };
  function observationFailed(error: unknown) {
    stopObservation();
    if (
      isErrorType(error, "forbidden") ||
      isErrorType(error, "not_found") ||
      isErrorType(error, "unauthenticated") ||
      isRuntimeAuthenticationFailure(error)
    ) {
      store().replaceServerScope([sessionId]);
    }
    reportSynchronizationFailure(error);
  }
  async function observe(): Promise<boolean> {
    stopObservation();
    observation = new AbortController();
    const opened = openWatch(observation.signal);
    openingWatch = opened;
    try {
      return await opened;
    } finally {
      if (openingWatch === opened) openingWatch = undefined;
    }
  }
  async function openWatch(signal: AbortSignal): Promise<boolean> {
    const previews = new SessionPreviews();
    try {
      const watch = await client().sessions.watch({ sessionId }, signal);
      if (signal.aborted) return false;
      if (watch.result.kind !== "snapshot") throw new Error("missing initial session snapshot");
      observed = watch.result.view;
      const historyId = observed.info.card.session.historyId;
      const initial = project();
      void (async () => {
        for await (const event of watch.events) {
          if (signal.aborted) return;
          if (event.reset) {
            recordSessionEvent("reset");
            stopObservation();
            store().replaceServerScope([sessionId]);
            if (event.reset.canReload) void observe();
            return;
          }
          if (event.change) {
            recordSessionEvent("change");
            if (!observed) throw new Error("missing watch baseline");
            observed = applySessionChange(observed, event.change);
            void project();
          } else {
            recordSessionEvent(event.previewEnd ? "previewEnd" : "preview");
            if (event.previewEnd) previews.end(event.previewEnd);
            else previews.append(event.preview);
            store().setPreviews(sessionId, previews.messages(sessionId, historyId));
          }
        }
      })().catch((error: unknown) => {
        if (signal.aborted) return;
        observationFailed(error);
      });
      return await initial;
    } catch (error) {
      if (!signal.aborted) {
        observationFailed(error);
      }
      return false;
    }
  }
  const runOpening = createRunOpeningController({
    sessionId,
    isCanceled: () => disposed,
    onBegin: () => store().setCommandError(sessionId, null),
    setStartError: (error) => store().setCommandError(sessionId, error),
    onRejected: () => {
      void refresh();
    },
  });
  const acceptance = ({
    runId,
    userItemId,
    sessionId: target,
  }: Started): AgentOpeningAcceptance => {
    if (target !== sessionId) throw new Error("run accepted for another session");
    return { status: "accepted", sessionId, runId, userItemId };
  };
  const afterAdmission = async () => {
    await refresh();
  };

  const send = (
    input: DraftPart[],
    options: AgentRunStartOptions = {},
  ): Promise<AgentInputSettlement> | null => {
    if (
      !commandsReady() ||
      runOpening.isStarting() ||
      store().sessions[sessionId]?.openingCommands.length
    )
      return null;
    const view = store().sessions[sessionId]?.view;
    if (!view?.historyId || !view.start?.allowed || !view.start.condition) return null;
    const target = {
      kind: "existing" as const,
      sessionId,
      historyId: view.historyId,
      condition: view.start.condition.token,
    };
    const optimistic = createOptimisticUserMessage(input);
    store().appendLocalMessage(sessionId, optimistic.message);
    let original: RunStartRecovery | undefined;
    const opening = runOpening.begin(
      () =>
        runOpenings.start(target, input, options, (command) => {
          original = command;
        }),
      {
        onResult: (opening) =>
          store().reconcileMessageIdentity(sessionId, optimistic.localId, opening.userItemId),
        releaseProvisional: () => store().dropMessage(sessionId, optimistic.localId),
        observe: afterAdmission,
      },
    );
    return settleAgentInput(opening.then(acceptance), {
      key: () => original?.idempotencyKey,
      isUnknown: (error) => agentAccess.runtime.isInputReceiptUnknown(error),
      recover: () => {
        if (!original) throw new Error("input command omitted its original handle");
        return recoverStart(original);
      },
    });
  };

  function recoverStart(original: RunStartRecovery): Promise<AgentInputSettlement> {
    if (disposed || runOpening.isStarting())
      throw new Error("session is not ready to recover the original input");
    const opening = runOpening.begin(original.retry, {
      onResult: () => store().projectOpeningAccepted(sessionId, original.idempotencyKey),
      observe: afterAdmission,
    });
    return settleAgentInput(opening.then(acceptance), {
      key: () => original.idempotencyKey,
      isUnknown: (error) => agentAccess.runtime.isInputReceiptUnknown(error),
      recover: () => recoverStart(original),
    });
  }

  const respond = (
    request: RespondRunRequest,
    onSettled?: () => void,
    onStartError?: () => void,
  ): boolean => {
    const entry = store().sessions[sessionId];
    if (
      !commandsReady() ||
      runOpening.isStarting() ||
      !entry ||
      entry.openingCommands.length ||
      request.sessionId !== sessionId ||
      entry.view.historyId !== request.historyId ||
      entry.view.openSet?.condition !== request.condition
    )
      return false;
    runOpening.begin(() => runOpenings.respond(request), {
      onResult: onSettled,
      releaseProvisional: onStartError,
      observe: afterAdmission,
    });
    return true;
  };

  const createCancellationGeneration = () => {
    let generationClient: ReturnType<typeof client> | null = null;
    const admittedClient = () => (generationClient ??= client());
    return createRunCancellationController({
      readHistory: (runId) => {
        if (!commandsReady()) return null;
        const view = store().sessions[sessionId]?.view;
        const run = view?.runsById.get(runId);
        return run && run.status !== "finished" ? (view?.historyId ?? null) : null;
      },
      execute: async (runId, historyId) => {
        const runtime = admittedClient();
        const target = { sessionId, historyId, runId };
        const { run } = await runtime.runs.get(target);
        if (run.status === "finished" || run.stopping) return;
        const action = run.actions.cancel;
        if (!action.allowed || !action.condition) throw new Error(action.reason);
        const receipt = await runtime.runs.cancel({ ...target, condition: action.condition.token });
        if (receipt.runId !== runId) throw new Error("runtime canceled a different run");
      },
      revalidateTerminal: async (runId) =>
        (await refresh()) &&
        store().sessions[sessionId]?.view.runsById.get(runId)?.status === "finished",
      onSettled: async () => {
        void queryClient.invalidateQueries({
          queryKey: agentAccess.usage.queryKey(sessionId),
        });
        await refresh();
      },
      onSynchronizationFailed: reportSynchronizationFailure,
      onFailure: (runId, error) => {
        console.error("[agent] run cancellation failed:", sessionId, runId, error);
        const problem = agentProblemFromRpcFailure(error);
        if (problem) store().setCommandError(sessionId, problem);
      },
    });
  };
  let runCancellation = createCancellationGeneration();

  const stop = (): boolean => {
    if (!commandsReady()) return false;
    const view = store().sessions[sessionId]?.view;
    const root = view ? selectCurrentRootRun(view) : null;
    return root !== null && root.status !== "finished" && runCancellation.cancel(root.id);
  };

  store().setRetryOpening(sessionId, (command) => {
    if (!commandsReady() || runOpening.isStarting()) return null;
    if (!store().sessions[sessionId]?.openingCommands.includes(command)) return null;
    const opening = runOpening.begin(command.retry, {
      onResult: () => store().projectOpeningAccepted(sessionId, command.idempotencyKey),
      observe: afterAdmission,
    });
    const settlement = opening;
    void settlement.catch(() => {});
    return settlement;
  });
  store().setSynchronize(sessionId, (ownership) => {
    if (
      ownership === "replace-live" ||
      ownership === "retire-live" ||
      ownership === "replace-server"
    ) {
      publishActions(false);
      runOpening.retire();
      runCancellation.retire();
      if (ownership === "retire-live") {
        stopObservation();
        return Promise.resolve(false);
      }
      runCancellation = createCancellationGeneration();
      store().setRunCancellation(sessionId, runCancellation);
      return observe();
    }
    return refresh();
  });
  store().setRunCancellation(sessionId, runCancellation);
  const stopSettlements = projection.subscribeRootRunSettlements((settlement) => {
    if (settlement.sessionId === sessionId)
      void queryClient.invalidateQueries({ queryKey: agentAccess.usage.queryKey(sessionId) });
  });
  void observe();

  return () => {
    disposed = true;
    runOpening.retire();
    runCancellation.retire();
    stopSettlements();
    stopObservation();
    projectionSynchronization.dispose();
    store().setRetryOpening(sessionId, null);
    store().setSynchronize(sessionId, null);
    store().setRunCancellation(sessionId, null);
  };
}
