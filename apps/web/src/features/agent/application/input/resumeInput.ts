import { type AgentDependencies } from "@/features/agent/application/agentDependencies";

/** Finds out what became of everything the last connection left open, and sends what never arrived. */
export function resumeInput({ commands, runtime, view }: AgentDependencies): void {
  for (const { sessionId, opening } of runtime.resumeOpenings()) {
    void opening.catch((error: unknown) => {
      if (runtime.isInputReceiptUnknown(error))
        void view.getSession(sessionId)?.synchronize?.("after-live");
    });
  }
  commands.current().resumeSteers();
}
