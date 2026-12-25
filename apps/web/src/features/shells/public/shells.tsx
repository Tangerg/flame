export { openShellOutput } from "@/features/shells/application/openShellOutput";
export type { ShellsAccess } from "@/features/shells/application/shellsAccess";
export { ShellsProvider } from "@/features/shells/application/shellsContext";
export {
  SESSION_SHELLS_KEY,
  shellIsRunning,
  useRunningShells,
  useSessionShell,
  type SessionShell,
} from "@/features/shells/application/sessionShells";
export { ShellStopButton } from "@/features/shells/ui/ShellStopButton";
