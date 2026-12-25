import type { SessionShell } from "./sessionShells";

export type ShellKey = Pick<SessionShell, "id" | "sessionId">;

export type ShellOutput =
  /** `more` says that later output is already waiting. */
  | { kind: "text"; bytes: Uint8Array; next: string; more: boolean }
  | { kind: "end" }
  /** The Runtime let go of what comes next. */
  | { kind: "released" };

export interface ShellsAccess {
  stop(shell: ShellKey): Promise<void>;
  /** Everything written after `from`, then what is written from now on. */
  follow(
    shell: ShellKey,
    from: string | undefined,
    signal: AbortSignal,
  ): AsyncIterable<ShellOutput>;
}

export const SHELL_OUTPUT_VIEW = "shell-output";
