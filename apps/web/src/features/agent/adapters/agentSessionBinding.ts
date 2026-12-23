import { recordSessionEvent } from "@/lib/metrics";
import { settleBeforeAbort } from "@/lib/asyncOwnership";

import { SessionPreviews } from "./sessionPreviews";
import type { SessionView, Started, RespondRunRequest } from "@flame/runtime-client";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import type { AgentSessionActions } from "@/features/agent/application/session/sessionAccess";
import { type AgentStoreOwner } from "@/features/agent/adapters/agentStore";
import { type FlameClient } from "@flame/runtime-client";
import { t } from "@/lib/i18n/index";
import { type RuntimeRunOpenings, type RunStartRecovery } from "./runtimeRunOpenings";
import {
  applySessionChange,
  isErrorType,
  RpcConnectionError,
  RpcStreamError,
  SessionGapError,
} from "@flame/runtime-client";
import {
  settleAgentInput,
  type AgentInputSettlement,
  type AgentOpeningAcceptance,
} from "@/features/agent/application/input/inputSubmission";
import { replaceCachedRead } from "@/lib/queryClient";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";
import { selectInputTarget } from "@/features/agent/application/input/inputTarget";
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

  let observation: { controller: AbortController; actions: AgentSessionActions } | null = null;
  let disposed = false;

  const reportSynchronizationFailure = (error: unknown) => {
    if (
      error instanceof RpcConnectionError ||
      (error instanceof RpcStreamError && error.reconnect) ||
      isRuntimeAuthenticationFailure(error)
    ) {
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
        if (disposed || signal.aborted || !observation || !cursor) return false;
        // Receipt recovery or a racing detail read can advance past queued
        // events. Resume incremental projection only at a shared position.
        needsSnapshot = observed?.cursor !== cursor;
        if (store().sessions[sessionId]?.actions !== observation.actions)
          store().setActions(sessionId, observation.actions);
        return true;
      } catch (error) {
        if (!signal.aborted && !disposed) reportSynchronizationFailure(error);
        return false;
      }
    },
  });
  const project = () => {
    if (!observation || disposed) return Promise.resolve(false);
    return projectionSynchronization.request();
  };
  const refresh = () => {
    if (openingWatch) return openingWatch;
    needsSnapshot = true;
    return project();
  };
  const stopObservation = () => {
    if (!observation) return;
    const current = observation;
    observation = null;
    openingWatch = undefined;
    observed = undefined;
    needsSnapshot = false;
    projectionSynchronization.retire();
    current.controller.abort();
    store().setActions(sessionId, null);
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
  function resetObservation() {
    recordSessionEvent("reset");
    stopObservation();
    store().replaceServerScope([sessionId]);
  }
  async function observe(rebuildingGap = false): Promise<boolean> {
    stopObservation();
    if (disposed) return false;
    const controller = new AbortController();
    observation = { controller, actions: createActions(controller.signal) };
    const opened = openWatch(controller.signal, rebuildingGap);
    openingWatch = opened;
    try {
      return await opened;
    } finally {
      if (openingWatch === opened) openingWatch = undefined;
    }
  }
  async function openWatch(signal: AbortSignal, rebuildingGap: boolean): Promise<boolean> {
    const previews = new SessionPreviews();
    // WebKit can suspend animation frames for an occluded window while
    // network events keep arriving. Batch bursts without waiting for paint.
    const previewInterval = 1000 / 60;
    let due = 0;
    let pending: ReturnType<typeof setTimeout> | undefined;
    const publishPreviews = () => {
      clearTimeout(pending);
      pending = undefined;
      if (signal.aborted) return;
      const entry = store().sessions[sessionId];
      if (!entry) return;
      previews.prune(entry.view);
      due = performance.now() + previewInterval;
      store().setPreviews(sessionId, previews.snapshot());
    };
    const schedulePreview = () => {
      const delay = due - performance.now();
      if (delay <= 0) publishPreviews();
      else pending ??= setTimeout(publishPreviews, delay);
    };
    signal.addEventListener("abort", () => clearTimeout(pending), { once: true });
    try {
      const watch = await client().sessions.watch({ sessionId }, signal);
      if (signal.aborted) return false;
      if (watch.result.kind !== "snapshot") throw new Error("missing initial session snapshot");
      observed = watch.result.view;
      const initial = project();
      let projecting = initial;
      void (async () => {
        for await (const event of watch.events) {
          if (signal.aborted) return;
          if (event.reset) {
            resetObservation();
            if (event.reset.canReload) void observe();
            return;
          }
          if (event.change) {
            recordSessionEvent("change");
            if (!observed) throw new Error("missing watch baseline");
            observed = applySessionChange(observed, event.change);
            rebuildingGap = false;
            projecting = project();
            void projecting.then((committed) => {
              if (committed && store().sessions[sessionId]?.previews.length) publishPreviews();
            });
          } else if (event.previewEnd) {
            recordSessionEvent("previewEnd");
            const end = event.previewEnd;
            const clear = () => {
              previews.end(end);
              publishPreviews();
            };
            // A settled boundary follows its committed batch on the wire, but
            // the batch can still be resolving referenced history and media.
            if (end.reason === "settled") void projecting.then(clear);
            else clear();
          } else {
            recordSessionEvent("preview");
            if (previews.append(event.preview)) schedulePreview();
          }
        }
        if (!signal.aborted) throw new RpcConnectionError("session observation ended unexpectedly");
      })().catch((error: unknown) => {
        if (signal.aborted) return;
        if (error instanceof SessionGapError) {
          resetObservation();
          // A new snapshot alone does not prove that incremental delivery works.
          if (!rebuildingGap) void observe(true);
          else reportSynchronizationFailure(error);
          return;
        }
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

  // Each watch publishes one set of actions after its first committed view.
  // A callback retained by a previous window or connection cannot act on the next one.
  function createActions(signal: AbortSignal): AgentSessionActions {
    const runOpening = createRunOpeningController({
      sessionId,
      isCanceled: () => signal.aborted,
      onBegin: () => store().setCommandError(sessionId, null),
      setStartError: (error) => {
        store().setCommandError(sessionId, error);
        // Nothing announces a folder that is gone, so every list still offers it.
        if (error.code === "workspace_unavailable") void replaceCachedRead();
      },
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
    // A fresh receipt does not supersede the ordered watch. Reconcile only if
    // its change raced the local message identity update, or the receipt was
    // recovered from an earlier connection which need not emit a new change.
    const afterAdmission = async ({ runId }: { runId: string }) => {
      if (
        observed?.info.current.active?.id === runId ||
        observed?.info.current.latest?.id === runId
      )
        await project();
    };
    const afterRecovery = async () => {
      await refresh();
    };

    const send = (input: DraftPart[]): Promise<AgentInputSettlement> | null => {
      if (signal.aborted || runOpening.isStarting()) return null;
      const selected = selectInputTarget(store().sessions[sessionId]);
      if (selected.kind !== "start") return null;
      const target = {
        kind: "existing" as const,
        sessionId,
        historyId: selected.historyId,
        condition: selected.condition,
      };
      const optimistic = createOptimisticUserMessage(input);
      store().appendLocalMessage(sessionId, optimistic.message);
      let original: RunStartRecovery | undefined;
      const opening = runOpening.begin(
        () =>
          runOpenings.start(target, input, (command) => {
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
      if (signal.aborted || runOpening.isStarting())
        throw new Error("session is not ready to recover the original input");
      const opening = runOpening.begin(original.retry, {
        onResult: () => store().projectOpeningAccepted(sessionId, original.idempotencyKey),
        observe: afterRecovery,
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
        signal.aborted ||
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

    let generationClient: ReturnType<typeof client> | null = null;
    const admittedClient = () => (generationClient ??= client());
    const boundRun = (runId: string, historyId: string) => {
      const view = store().sessions[sessionId]?.view;
      return view?.historyId === historyId ? view.runsById.get(runId) : undefined;
    };
    const cancellation = createRunCancellationController({
      capture: (runId) => {
        if (signal.aborted) return null;
        const view = store().sessions[sessionId]?.view;
        const run = view?.runsById.get(runId);
        const action = run?.actions.cancel;
        if (
          !view?.historyId ||
          !run ||
          run.stopping ||
          run.status === "finished" ||
          !action?.allowed ||
          !action.condition
        )
          return null;
        return { runId, historyId: view.historyId, condition: action.condition.token };
      },
      execute: async ({ runId, historyId, condition }) => {
        const receipt = await admittedClient().runs.cancel({
          sessionId,
          historyId,
          runId,
          condition,
        });
        if (receipt.runId !== runId) throw new Error("runtime canceled a different run");

        // The receipt can lead or trail the watch. Keep the button pending
        // until the bound view takes over, without superseding its detail read.
        const awaitingStop = () => {
          const run = boundRun(runId, historyId);
          return run !== undefined && !run.stopping && run.status !== "finished";
        };
        if (signal.aborted || !awaitingStop()) return;
        const observedStop = Promise.withResolvers<void>();
        const unsubscribe = projection.store.subscribe(() => {
          if (!awaitingStop()) observedStop.resolve();
        });
        try {
          await settleBeforeAbort(observedStop.promise, signal);
        } finally {
          unsubscribe();
        }
      },
      revalidateTerminal: async ({ runId, historyId }) => {
        const finished = () => boundRun(runId, historyId)?.status === "finished";
        return finished() || ((await refresh()) && finished());
      },
      onSynchronizationFailed: reportSynchronizationFailure,
      onFailure: (runId, error) => {
        console.error("[agent] run cancellation failed:", sessionId, runId, error);
        const problem = agentProblemFromRpcFailure(error);
        if (problem) store().setCommandError(sessionId, problem);
      },
    });

    const stop = (): boolean => {
      if (signal.aborted) return false;
      const view = store().sessions[sessionId]?.view;
      const root = view ? selectCurrentRootRun(view) : null;
      return root !== null && root.status !== "finished" && cancellation.cancel(root.id);
    };

    const retryOpening: AgentSessionActions["retryOpening"] = (command) => {
      if (signal.aborted || runOpening.isStarting()) return null;
      if (!store().sessions[sessionId]?.openingCommands.includes(command)) return null;
      const opening = runOpening.begin(command.retry, {
        onResult: () => store().projectOpeningAccepted(sessionId, command.idempotencyKey),
        observe: afterRecovery,
      });
      void opening.catch(() => {});
      return opening;
    };
    signal.addEventListener(
      "abort",
      () => {
        runOpening.retire();
        cancellation.retire();
      },
      { once: true },
    );
    return { send, stop, respond, retryOpening, cancellation };
  }

  store().setSynchronize(sessionId, (ownership) => {
    if (ownership === "retire-live") {
      stopObservation();
      return Promise.resolve(false);
    }
    if (ownership === "replace-live" || ownership === "replace-server") return observe();
    return refresh();
  });
  void observe();

  return () => {
    disposed = true;
    stopObservation();
    projectionSynchronization.dispose();
    store().setSynchronize(sessionId, null);
  };
}
