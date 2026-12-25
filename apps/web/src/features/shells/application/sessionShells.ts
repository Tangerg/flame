import type { ShellState } from "@flame/runtime-client/wire";
import { createParameterizedDataQuery } from "@/extensions/dataQuery";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useActiveHistoryId } from "@/features/agent/public/sessionMaterial";

/** A command the Runtime kept hold of: it runs on in the background, or wrote a long output. */
export interface SessionShell {
  readonly id: string;
  readonly sessionId: string;
  readonly itemId: string;
  /** What it is for, in the agent's words. */
  readonly title: string;
  readonly state: ShellState;
  readonly exitCode?: number;
}

export interface ShellCommandRef {
  readonly sessionId: string;
  readonly historyId: string;
  readonly itemId: string;
}

export const SESSION_SHELLS_KEY = "session.shells";
export const SHELL_COMMAND_KEY = "session.shellCommand";

const useShells = createParameterizedDataQuery<{ sessionId: string }, readonly SessionShell[]>(
  SESSION_SHELLS_KEY,
);

const useCommand = createParameterizedDataQuery<ShellCommandRef, string | null>(SHELL_COMMAND_KEY);

const NONE: readonly SessionShell[] = [];

/** The commands of the open session, or nothing until they are read. */
export function useSessionShells(): readonly SessionShell[] | undefined {
  const sessionId = useActiveSessionId();
  return useShells(sessionId ? { sessionId } : undefined).data;
}

export function useSessionShell(shellId: string | undefined): SessionShell | undefined {
  const sessionId = useActiveSessionId();
  const { data } = useShells(shellId && sessionId ? { sessionId } : undefined);
  return shellId === undefined ? undefined : data?.find(({ id }) => id === shellId);
}

export function shellIsRunning({ state }: Pick<SessionShell, "state">): boolean {
  return state === "running" || state === "stopping";
}

export function useRunningShells(): readonly SessionShell[] {
  return useSessionShells()?.filter(shellIsRunning) ?? NONE;
}

/** The command as it was run: undefined while it is read, null when it cannot be. */
export function useShellCommand({
  sessionId,
  itemId,
}: Pick<SessionShell, "sessionId" | "itemId">): string | null | undefined {
  const historyId = useActiveHistoryId();
  const { data, isError } = useCommand(historyId ? { sessionId, historyId, itemId } : undefined);
  return isError ? null : data;
}
