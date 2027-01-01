import { useMemo } from "react";
import {
  contributionTopic,
  useRuntimeSnapshot,
  type ToolResultComponentContext,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { projectNumber } from "@frame/sdk/json";
import { consoleOperations } from "./operations";

/** A terminal in which the agent runs a program. */
export interface AgentTerminal {
  kind: "agent";
  id: string;
  /** Where its program started. */
  directory: string;
  command: string;
  /** How its program ended. */
  exitCode?: number;
}

/** A terminal in which the reader works. */
export interface ShellTerminal {
  kind: "shell";
  id: string;
  directory: string;
  /** Tells the terminals of a Session apart. */
  number: number;
  /** The command that has run in it for a moment, if its shell tells. */
  running?: string;
  isShared: boolean;
}

export type SessionTerminal = AgentTerminal | ShellTerminal;

function byAge(a: { openedAt: string }, b: { openedAt: string }) {
  return Date.parse(a.openedAt) - Date.parse(b.openedAt);
}

/** The terminals of a Session, the latest one last. */
export function useTerminals(
  context: WorkbenchContext | ToolResultComponentContext,
  sessionId: string,
) {
  const operations = useMemo(() => consoleOperations(context), [context]);
  const reading = useRuntimeSnapshot<readonly SessionTerminal[]>(
    context,
    [contributionTopic(context)],
    async (signal) => {
      const { terminals, shells } = await operations.query(
        "flame.workspace-console/terminals.v1",
        { sessionId },
        signal,
      );
      return [
        ...terminals.map(({ exitCode, ...agent }) => ({
          ...agent,
          kind: "agent" as const,
          exitCode:
            exitCode === undefined ? undefined : projectNumber(exitCode),
        })),
        ...shells.map(({ number, shared, ...shell }) => ({
          ...shell,
          kind: "shell" as const,
          number: projectNumber(number),
          isShared: shared,
        })),
      ].sort(byAge);
    },
  );
  return {
    reading,
    /** Opens a terminal, whose shell starts as soon as it is shown. */
    open: async (directory: string, project: string) => {
      const { terminal } = await operations.command(
        "flame.workspace-console/open.v1",
        { sessionId, directory, project },
      );
      return terminal;
    },
    /** Tells whether the terminal stays open, because a program runs in it. */
    close: async (terminal: string, { onlyIdle }: { onlyIdle: boolean }) => {
      const { busy } = await operations.command(
        "flame.workspace-console/close.v1",
        { terminal, idle: onlyIdle },
      );
      return busy;
    },
  };
}
