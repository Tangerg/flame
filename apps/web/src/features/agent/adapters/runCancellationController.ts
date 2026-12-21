import { isErrorType } from "@flame/runtime-client";
import { GenerationRetiredError } from "@/lib/asyncOwnership";
import { RetirableTaskCohort } from "@/lib/taskQueue";
import { type RunCancellationAccess } from "@/features/agent/application/session/sessionAccess";
interface Cancellation {
  runId: string;
  historyId: string;
  condition: string;
}

interface RunCancellationControllerOptions {
  capture: (runId: string) => Cancellation | null;
  execute: (target: Cancellation) => Promise<void>;
  revalidateTerminal: (runId: string) => Promise<boolean>;
  onSettled: () => Promise<void>;
  onFailure: (runId: string, error: unknown) => void;
  onSynchronizationFailed: (error: unknown) => void;
}

interface RunCancellationController extends RunCancellationAccess {
  retire(): void;
}

export function createRunCancellationController({
  capture,
  execute,
  revalidateTerminal,
  onSettled,
  onFailure,
  onSynchronizationFailed,
}: RunCancellationControllerOptions): RunCancellationController {
  const pending = new Set<string>();
  const listeners = new Set<() => void>();
  const notify = () => listeners.forEach((listener) => listener());
  const retiredError = new GenerationRetiredError("run_cancellation_generation");
  const cohort = new RetirableTaskCohort(retiredError);

  return {
    isPending: (runId) => pending.has(runId),
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    cancel(runId) {
      if (cohort.retired) return false;
      const target = capture(runId);
      if (!target || pending.has(runId)) return false;
      pending.add(runId);
      notify();

      void cohort
        .run(() => execute(target))
        .then(onSettled)
        .catch(async (error: unknown) => {
          if (error === retiredError) return;
          let superseded = false;
          try {
            superseded = await cohort.run(() => revalidateTerminal(runId));
          } catch (revalidationError) {
            if (revalidationError === retiredError) return;
            onSynchronizationFailed(revalidationError);
          }
          if (
            superseded &&
            (isErrorType(error, "run_not_cancellable") || isErrorType(error, "condition_stale"))
          ) {
            return onSettled();
          }
          onFailure(runId, error);
        })
        .finally(() => {
          if (pending.delete(runId)) notify();
        });
      return true;
    },
    retire() {
      cohort.retire();
      pending.clear();
      notify();
    },
  };
}
