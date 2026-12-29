import { mutationSettlementIsUnknown } from "@flame/runtime-client";
import { lostConnection } from "@/features/agent/application/acrossConnections";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";

/** Finds out what became of everything the last connection left open, and sends what never arrived. */
export function resumeInput({ commands, connection, runtime, view }: AgentDependencies): void {
  const generation = connection.connectionGeneration();
  for (const { sessionId, opening } of runtime.resumeOpenings()) {
    void opening.catch((error: unknown) => {
      if (generation && lostConnection(connection, generation, error)) return;
      if (mutationSettlementIsUnknown(error)) {
        void view.getSession(sessionId)?.synchronize?.("after-live");
      }
    });
  }
  commands.current().resumeSteers();
}
