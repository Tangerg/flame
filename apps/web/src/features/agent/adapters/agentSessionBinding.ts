import { recordSessionEvent } from "@/lib/metrics";

import { SessionPreviews } from "./sessionPreviews";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import type { AgentSessionActions } from "@/features/agent/application/session/sessionAccess";
import type { AgentStoreOwner } from "./agentStore";
import { t } from "@/lib/i18n/index";
import type { RuntimeRunOpenings, SentOpening } from "./runtimeRunOpenings";
import { readEarlierTurns, readShownTurns } from "./sessionHistory";
import {
  applySessionChange,
  isErrorType,
  mutationSettlementIsUnknown,
  type FlameClient,
  type RespondRunRequest,
  type RunAdmission,
  type SessionView,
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
  // Everything this window knows of the history. The page is drawn from it alone.
  let observed: SessionView | undefined;
  const projectionSynchronization = createSessionProjectionSynchronization({
    async synchronize(signal) {
      if (!observed) return false;
      try {
        const shown = await refreshAgentSessionProjection(agentAccess, sessionId, {
          signal,
          baseline: observed,
          canCommit: () => !signal.aborted && !disposed,
        });
        if (disposed || signal.aborted || !observation || !shown) return false;
        if (store().sessions[sessionId]?.actions !== observation.actions) {
          store().setActions(sessionId, observation.actions);
        }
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
  const refresh = () => openingWatch ?? project();
  const stopObservation = () => {
    if (!observation) return;
    const current = observation;
    observation = null;
    openingWatch = undefined;
    observed = undefined;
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
  // What was read stays on the page until the next watch has it anew. A sent message keeps
  // its row that way.
  function resetObservation() {
    recordSessionEvent("reset");
    stopObservation();
    store().retireProjectionGeneration([sessionId]);
  }
  async function observe(): Promise<boolean> {
    stopObservation();
    if (disposed) return false;
    const controller = new AbortController();
    observation = { controller, actions: createActions(controller.signal) };
    const opened = openWatch(controller.signal);
    openingWatch = opened;
    try {
      return await opened;
    } finally {
      if (openingWatch === opened) openingWatch = undefined;
    }
  }
  async function openWatch(signal: AbortSignal): Promise<boolean> {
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
      store().setPreviews(sessionId, previews.snapshot());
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
    try {
      const runtime = client();
      const watch = await runtime.sessions.watch(
        { sessionId, itemLimit: runtime.maximumPageSize },
        signal,
      );
      const shown = store().sessions[sessionId]?.view;
      const opening = await readShownTurns(runtime, watch.result, shown, signal);
      if (signal.aborted) return false;
      observed = opening;
      const initial = project();
      void initial.then((committed) => committed && schedulePreview());
      let projecting = initial;
      void (async () => {
        for await (const event of watch.events) {
          if (signal.aborted) return;
          if (event.reset) {
            resetObservation();
            if (event.reset.reason === "historyChanged") {
              void observe();
            } else {
              store().replaceServerScope([sessionId]);
            }
            return;
          }
          if (event.change) {
            recordSessionEvent("change");
            if (!observed) throw new Error("missing watch baseline");
            observed = applySessionChange(observed, event.change);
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
            if (end.reason === "settled") {
              void projecting.then(clear);
            } else {
              clear();
            }
          } else {
            recordSessionEvent("preview");
            if (previews.append(event.preview)) {
              if (trace) received ??= performance.now();
              schedulePreview();
            }
          }
        }
        if (!signal.aborted) throw new RpcConnectionError("session observation ended unexpectedly");
      })().catch((error: unknown) => {
        if (!signal.aborted) observationFailed(error);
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
      if (admission.status === "retired") {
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
    const loadEarlier: AgentSessionActions["loadEarlier"] = async (reading) => {
      const cursor = observed?.items.next;
      if (signal.aborted || !observed || !cursor) return;
      const pages = await readEarlierTurns(
        client(),
        observed,
        reading ? AbortSignal.any([signal, reading]) : signal,
      );
      if (signal.aborted || observed.items.next !== cursor) return;
      observed = withEarlierHistory(observed, ...pages);
      await project();
    };
    signal.addEventListener("abort", () => runOpening.retire(), { once: true });
    return { send, respond, retryOpening, loadEarlier };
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
