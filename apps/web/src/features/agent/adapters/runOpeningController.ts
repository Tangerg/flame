import { type AgentProblem } from "@/features/agent/public/sessionView";
import { endSpan, startRunSpan, withSpan } from "@/lib/observability/tracing";
import { agentProblemFromRpcFailure } from "@/features/agent/adapters/rpcProblem";
import { mutationSettlementIsUnknown } from "@flame/runtime-client";
type OpenedRun = { runId: string };

interface RunOpeningControllerOptions {
  sessionId: string;
  isCanceled: () => boolean;
  onBegin: () => void;
  setStartError: (error: AgentProblem) => void;
  onRejected: (error: unknown) => void;
}

interface RunOpeningController {
  isStarting: () => boolean;
  begin: <Result extends OpenedRun>(
    open: () => Promise<Result>,
    callbacks?: {
      observe?: () => Promise<void>;
      onResult?: (opening: Result) => void;
      releaseProvisional?: () => void;
    },
  ) => Promise<Result>;
  retire: () => void;
}

export function createRunOpeningController({
  sessionId,
  isCanceled,
  onBegin,
  setStartError,
  onRejected,
}: RunOpeningControllerOptions): RunOpeningController {
  let active: { releasePending(): void } | null = null;

  return {
    isStarting: () => active !== null,
    begin(open, { observe, onResult, releaseProvisional } = {}) {
      active?.releasePending();
      onBegin();
      const span = startRunSpan({ "flame.session_id": sessionId });
      let failure: unknown;
      let releasePendingView = releaseProvisional;
      const releasePending = () => {
        const release = releasePendingView;
        releasePendingView = undefined;
        release?.();
      };
      const openingLease = { releasePending };
      active = openingLease;
      let opening: ReturnType<typeof open>;
      try {
        opening = withSpan(span, open);
      } catch (err) {
        opening = Promise.reject(err);
      }
      void opening
        .then(
          async (opening) => {
            span.setAttribute("flame.run_id", opening.runId);
            if (isCanceled() || active !== openingLease) {
              return;
            }
            try {
              releasePendingView = undefined;
              onResult?.(opening);
              await observe?.();
            } catch (err) {
              if (isCanceled() || active !== openingLease) return;
              failure = err;
              console.error("[agent] accepted command refresh failed:", sessionId, err);
            }
          },
          (err: unknown) => {
            failure = err;
            if (isCanceled() || active !== openingLease) return;
            active = null;
            releasePending();
            console.error("[agent] run failed to start:", sessionId, err);
            onRejected(err);
            if (mutationSettlementIsUnknown(err)) return;
            const problem = agentProblemFromRpcFailure(err);
            if (problem) setStartError(problem);
          },
        )
        .finally(() => {
          if (active === openingLease) active = null;
          endSpan(span, failure);
        });
      // A view may retire while the connection still owns the opening.
      return opening;
    },
    retire() {
      const opening = active;
      active = null;
      opening?.releasePending();
    },
  };
}
