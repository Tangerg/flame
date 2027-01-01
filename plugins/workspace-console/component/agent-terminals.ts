import { useMemo } from "react";
import {
  contributionTopic,
  useRuntimeSnapshot,
  type ToolResultComponentContext,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { projectNumber } from "@frame/sdk/json";
import type { AgentTerminal as Listed } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { consoleOperations } from "./operations";

/** A terminal that the agent opened. It has an exit code once its program ended. */
export type AgentTerminal = Omit<Listed, "exitCode"> & { exitCode?: number };

/** The terminals that the agent has open in a Session, the latest one last. */
export function useAgentTerminals(
  context: WorkbenchContext | ToolResultComponentContext,
  sessionId: string,
) {
  const operations = useMemo(() => consoleOperations(context), [context]);
  const reading = useRuntimeSnapshot<readonly AgentTerminal[]>(
    context,
    [contributionTopic(context)],
    async (signal) => {
      const { terminals } = await operations.query(
        "flame.workspace-console/terminals.v1",
        { sessionId },
        signal,
      );
      return terminals.map(({ exitCode, ...terminal }) => ({
        ...terminal,
        exitCode: exitCode === undefined ? undefined : projectNumber(exitCode),
      }));
    },
  );
  return {
    reading,
    /** Ends the program. Nobody can read its last screen after that. */
    close: async (terminal: string) => {
      await operations.command("flame.workspace-console/close.v1", {
        terminal,
      });
    },
  };
}
