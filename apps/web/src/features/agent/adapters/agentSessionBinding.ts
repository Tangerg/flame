import { recordSessionEvent } from "@/lib/metrics";

import { SessionPreviews } from "./sessionPreviews";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import type { AgentSessionActions } from "@/features/agent/application/session/sessionAccess";
import type { AgentStoreOwner } from "./agentStore";
import { t } from "@/lib/i18n/index";
import type { RuntimeRunOpenings, SentOpening } from "./runtimeRunOpenings";
import { readEarlierTurns, readShownPages } from "./sessionHistory";
import type { ItemPage } from "@flame/runtime-client/wire";
import {
  applySessionChange,
  isErrorType,
  mutationSettlementIsUnknown,
  type FlameClient,
  type RespondRunRequest,
  type RunAdmission,
  type SessionReset,
  RpcConnectionError,
  RpcStreamError,
  withEarlierHistory,
} from "@flame/runtime-client";
import {
  settleAgentInput,
  type AgentInputSettlement,
} from "@/features/agent/application/input/inputSubmission";
import { replaceCachedRead } from "@/lib/queryClient";
import { lineWentDown } from "@/features/agent/application/acrossConnections";
import { selectInputTarget } from "@/features/agent/application/input/inputTarget";
import { refreshAgentSessionProjection } from "@/features/agent/application/session/refreshSessionProjection";
import { createOptimisticUserMessage } from "@/features/agent/application/view/optimisticUserMessage";
import { openingMessageId } from "@/features/agent/application/view/optimisticMessageIdentity";
import { createRunOpeningController } from "./runOpeningController";
import { agentProblemFromRpcFailure } from "./rpcProblem";
import type { AgentProblem } from "@/features/agent/public/sessionView";
import { createSessionProjectionSynchronization } from "@/features/agent/application/session/sessionProjectionSynchronization";
import { isRuntimeAuthenticationFailure } from "@/features/connection/public/serviceStatus";

/** Session access, projection and in-flight openings share a connection lifetime. */
export interface AgentSessionDependencies {
  agentAccess: AgentDependencies;
  projection: AgentStoreOwner;
  runOpenings: RuntimeRunOpenings;
}

/** Observes one session until the returned cleanup releases the watch and its pending preview batch. */
export function bindAgentSession(
  { agentAccess, projection, runOpenings }: AgentSessionDependencies,
  client: () => FlameClient,
  sessionId: string,
  reportConnectionLoss: () => void,
): () => void {
  const store = projection.store.getState;
  store().ensureSession(sessionId);

  type Observation = {
    controller: AbortController;
    opening: PromiseWithResolvers<boolean>;
    project?: () => Promise<boolean>;
  };
  let observation: Observation | undefined;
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

  const refresh = () => {
    if (!observation) return Promise.resolve(false);
    return observation.project?.() ?? observation.opening.promise;
  };
  const retireWatch = () => {
    if (!observation) return;
    const current = observation;
    observation = undefined;
    current.controller.abort();
    store().setActions(sessionId, null);
    if (!current.project) return current.opening;
  };
  const stopObservation = () => retireWatch()?.resolve(false);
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
  function resetObservation(reason: SessionReset["reason"]) {
    recordSessionEvent("reset");
    if (reason === "deleted") {
      stopObservation();
      store().replaceServerScope([sessionId]);
      return;
    }
    // Readers waiting for the first usable view follow a replacement of this history.
    const opening = retireWatch();
    store().retireProjectionGeneration([sessionId]);
    void observe(opening);
  }
  function observe(opening = Promise.withResolvers<boolean>()): Promise<boolean> {
    if (disposed) {
      opening.resolve(false);
      return opening.promise;
    }
    const current: Observation = { controller: new AbortController(), opening };
    observation = current;
    void openWatch(current).catch((error: unknown) => {
      if (!current.controller.signal.aborted) observationFailed(error);
    });
    return opening.promise;
  }
  async function openWatch(current: Observation) {
    const { signal } = current.controller;
    const previews = new SessionPreviews();
    // WebKit can suspend animation frames for an occluded window while
    // network events keep arriving. Batch bursts without waiting for paint.
    const previewInterval = 1000 / 60;
    const trace = performance.getEntriesByName("flame.session", "mark").length > 0;
    let received: number | undefined;
    let due = 0;
    let pending: ReturnType<typeof setTimeout> | undefined;
    const publishPreviews = () => {
      clearTimeout(pending);
      pending = undefined;
      if (signal.aborted) return;
      const entry = store().sessions[sessionId];
      if (!entry) return;
      const start = trace ? performance.now() : undefined;
      previews.prune(entry.view);
      due = performance.now() + previewInterval;
      const published = previews.publish();
      if (published !== entry.previews) store().setPreviews(sessionId, published);
      if (received !== undefined && start !== undefined) {
        const end = performance.now();
        performance.measure("flame.session.batch", { start: received, end: start });
        performance.measure("flame.session.preview", { start, end });
        received = undefined;
      }
    };
    // A watch first repeats what is already written. It replaces the last one's text as a whole.
    const schedulePreview = () => {
      pending ??= setTimeout(publishPreviews, Math.max(0, due - performance.now()));
    };
    signal.addEventListener("abort", () => clearTimeout(pending), { once: true });
    const runtime = client();
    const watch = await runtime.sessions.watch(
      { sessionId, itemLimit: runtime.maximumPageSize },
      signal,
    );
    if (signal.aborted) return;
    // Changes and earlier pages extend this watch's one view, in either arrival order.
    let view = watch.result;
    const extend = async (pages: Promise<ItemPage[]>) => {
      const cursor = view.items.next;
      try {
        const earlier = await pages;
        if (signal.aborted || view.items.next !== cursor) return false;
        view = withEarlierHistory(view, ...earlier);
        return true;
      } catch (error) {
        if (signal.aborted) return false;
        if (!isErrorType(error, "history_changed")) throw error;
        resetObservation("historyChanged");
        return false;
      }
    };
    const actions = createActions(signal, async (reading) => {
      if (signal.aborted || !view.items.next) return;
      const scope = reading ? AbortSignal.any([signal, reading]) : signal;
      if (await extend(readEarlierTurns(runtime, view, scope))) await project();
    });
    const project = createSessionProjectionSynchronization(signal, async (read) => {
      try {
        const shown = await refreshAgentSessionProjection(agentAccess, sessionId, {
          signal: read,
          baseline: view,
        });
        if (read.aborted || !shown) return false;
        if (store().sessions[sessionId]?.actions !== actions) {
          store().setActions(sessionId, actions);
        }
        return true;
      } catch (error) {
        if (!read.aborted) reportSynchronizationFailure(error);
        return false;
      }
    });

    // Start consuming resets immediately. Only publish after the opening turns are whole.
    let projecting: Promise<boolean> | undefined;
    void (async () => {
      for await (const event of watch.events) {
        if (signal.aborted) return;
        if (event.reset) {
          resetObservation(event.reset.reason);
          return;
        }
        if (event.change) {
          recordSessionEvent("change");
          view = applySessionChange(view, event.change);
          if (!projecting) continue;
          projecting = project();
          void projecting.then((committed) => {
            if (committed && store().sessions[sessionId]?.previews.length) publishPreviews();
          });
        } else if (event.previewEnd) {
          recordSessionEvent("previewEnd");
          const end = event.previewEnd;
          const clear = () => {
            previews.end(end);
            if (projecting) publishPreviews();
          };
          // A settled boundary follows its committed batch on the wire, but
          // the batch can still be resolving referenced history and media.
          if (projecting && end.reason === "settled") {
            void projecting.then(clear);
          } else {
            clear();
          }
        } else {
          recordSessionEvent("preview");
          if (previews.append(event.preview) && projecting) {
            if (trace) received ??= performance.now();
            schedulePreview();
          }
        }
      }
      if (!signal.aborted) throw new RpcConnectionError("session observation ended unexpectedly");
    })().catch((error: unknown) => {
      if (!signal.aborted) observationFailed(error);
    });
    const shown = store().sessions[sessionId]?.view;
    if (!(await extend(readShownPages(runtime, watch.result, shown, signal)))) return;
    projecting = project();
    const committed = await projecting;
    if (signal.aborted) return;
    current.project = project;
    current.opening.resolve(committed);
    if (committed) schedulePreview();
  }

  // Each watch publishes one set of actions after its first committed view.
  // A callback retained by a previous window or connection cannot act on the next one.
  function createActions(
    signal: AbortSignal,
    loadEarlier: AgentSessionActions["loadEarlier"],
  ): AgentSessionActions {
    const showStartError = (error: AgentProblem) => {
      store().setCommandError(sessionId, error);
      // Nothing announces a folder that is gone, so every list still offers it.
      if (error.code === "workspace_unavailable") void replaceCachedRead();
    };
    const runOpening = createRunOpeningController({
      sessionId,
      isCanceled: () => signal.aborted,
      onBegin: () => store().setCommandError(sessionId, null),
      setStartError: showStartError,
      onRejected: (error) => {
        if (lineWentDown(error)) reportConnectionLoss();
        void refresh();
      },
    });
    // The watch publishes what a new receipt opened. One recovered from an earlier connection need
    // not emit a change.
    const afterRecovery = async () => {
      await refresh();
    };
    const openingSettled = (idempotencyKey: string, admission: RunAdmission) => {
      store().withdrawOpeningCommand(sessionId, idempotencyKey);
      const id = openingMessageId(idempotencyKey);
      if (
        admission.status === "retired" ||
        admission.historyId !== store().sessions[sessionId]?.view.session?.historyId
      ) {
        store().dropMessage(sessionId, id);
      } else if (admission.userItemId) {
        store().reconcileMessageIdentity(sessionId, id, admission.userItemId);
      }
    };

    // The row of a sent message follows its answer, which may come over a later connection.
    const followSentMessage = (rowId: string, { idempotencyKey, answered }: SentOpening) => {
      const sentId = openingMessageId(idempotencyKey);
      store().reconcileMessageIdentity(sessionId, rowId, sentId);
      void answered.then(
        (admission) => openingSettled(idempotencyKey, admission),
        (error: unknown) => {
          store().dropMessage(sessionId, sentId);
          const problem = signal.aborted ? agentProblemFromRpcFailure(error) : undefined;
          if (problem) showStartError(problem);
        },
      );
    };

    const send: AgentSessionActions["send"] = (input, rowKey) => {
      if (signal.aborted || runOpening.isStarting()) return null;
      const selected = selectInputTarget(store().sessions[sessionId]);
      if (selected.kind !== "start") return null;
      const target = {
        kind: "existing" as const,
        sessionId,
        historyId: selected.historyId,
        condition: selected.condition,
      };
      const row = createOptimisticUserMessage(input, rowKey);
      store().appendLocalMessage(sessionId, row);
      let sent: SentOpening | undefined;
      const opening = runOpening.begin(() =>
        runOpenings.start(target, input, (command) => {
          sent = command;
          followSentMessage(row.id, command);
        }),
      );
      const settlement = settleAgentInput(opening, {
        sent: () => sent,
        recover: () => {
          if (!sent) throw new Error("input command omitted its original handle");
          return recoverStart(sent);
        },
      });
      // What never left this window has no answer to wait for.
      void settlement.catch(() => store().dropMessage(sessionId, row.id));
      return settlement;
    };

    function recoverStart(original: SentOpening): Promise<AgentInputSettlement> {
      if (runOpening.isStarting()) {
        throw new Error("session is not ready to recover the original input");
      }
      // Once this window is gone, what the answer changes is for the next one to show.
      const opening = signal.aborted
        ? original.retry()
        : runOpening.begin(original.retry, { observe: afterRecovery });
      return settleAgentInput(opening, {
        sent: () => original,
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
        entry.view.session?.historyId !== request.historyId ||
        entry.view.requests[0]?.answer.condition !== request.condition
      ) {
        return false;
      }
      runOpening.begin(() => runOpenings.respond(request), {
        onResult: onSettled,
        releaseProvisional: onStartError,
      });
      return true;
    };

    const retryOpening: AgentSessionActions["retryOpening"] = (command) => {
      if (signal.aborted || runOpening.isStarting()) return null;
      if (!store().sessions[sessionId]?.openingCommands.includes(command)) return null;
      store().withdrawOpeningCommand(sessionId, command.idempotencyKey);
      const opening = runOpening.begin(command.retry, {
        onResult: (admission) => openingSettled(command.idempotencyKey, admission),
        observe: afterRecovery,
      });
      void opening.catch((error: unknown) => {
        if (!mutationSettlementIsUnknown(error)) {
          store().dropMessage(sessionId, openingMessageId(command.idempotencyKey));
        }
      });
      return opening;
    };
    signal.addEventListener("abort", () => runOpening.retire(), { once: true });
    return { send, respond, retryOpening, loadEarlier };
  }

  store().setSynchronize(sessionId, (ownership) => {
    if (ownership === "after-live") return refresh();
    stopObservation();
    return ownership === "retire-live" ? Promise.resolve(false) : observe();
  });
  void observe();

  return () => {
    disposed = true;
    stopObservation();
    store().setSynchronize(sessionId, null);
  };
}
