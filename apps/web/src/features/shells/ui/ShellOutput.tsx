import { useEffect, useState, useSyncExternalStore } from "react";
import { OutputPage } from "@flame/component-sdk/recorded-result";
import { Button, EmptyState, SkeletonList, useContentVisible } from "@flame/ui";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";
import {
  shellIsRunning,
  useSessionShells,
  useShellCommand,
  type SessionShell,
} from "@/features/shells/application/sessionShells";
import { ShellLog, type ShellLogView } from "@/features/shells/application/shellLog";
import { SHELL_OUTPUT_VIEW } from "@/features/shells/application/shellsAccess";
import { useShellsAccess } from "@/features/shells/application/shellsContext";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { type Translate, useLocale, useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { ShellStopButton } from "./ShellStopButton";

/** The last value there was, while there is none. */
function useLast<T>(value: T | null | undefined): T | undefined {
  const [last, setLast] = useState(value ?? undefined);
  if (value != null && value !== last) setLast(value);
  return value ?? last;
}

function newestShell(shells: readonly SessionShell[]): SessionShell | undefined {
  return shells.findLast(shellIsRunning) ?? shells.at(-1);
}

export function ShellOutput() {
  const t = useT();
  // A view that is not shown has no target, and a command that was let go is not listed.
  const target = useLast(useWorkspace().navigation.useViewTarget(SHELL_OUTPUT_VIEW));
  const shells = useSessionShells();
  const listed = shells && (target ? shells.find(({ id }) => id === target) : newestShell(shells));
  const last = useLast(listed);
  const shell = target && last?.id !== target ? undefined : last;
  if (shell) return <FollowedShell key={shell.id} shell={shell} />;
  if (!shells) return <SkeletonList count={6} label={t("common.loading")} />;
  return (
    <EmptyState
      icon={iconGlyph("terminal")}
      title={t(target ? "shells.released" : "shells.none")}
    />
  );
}

function useShellLog(shell: SessionShell) {
  const shells = useShellsAccess();
  const connection = useRuntimeCatalogGeneration();
  const visible = useContentVisible();
  const [log] = useState(() => new ShellLog());
  const [attempt, setAttempt] = useState(0);
  const { id, sessionId } = shell;
  useEffect(() => {
    if (!connection || !visible) return;
    const reading = new AbortController();
    void log.follow(
      (from) => shells.follow({ id, sessionId }, from, reading.signal),
      reading.signal,
    );
    return () => reading.abort();
  }, [shells, log, id, sessionId, connection, visible, attempt]);
  const view = useSyncExternalStore(log.subscribe, log.view);
  return { ...view, retry: () => setAttempt(attempt + 1) };
}

/** What became of a command that is over. */
function ending(t: Translate, shell: SessionShell): string {
  if (shell.state === "lost") return t("tool.state.unknown");
  if (shell.exitCode === undefined) return t("tool.meta.stopped");
  return t("tool.meta.exit", { code: shell.exitCode });
}

function status(
  t: Translate,
  shell: SessionShell,
  { lines, state }: ShellLogView,
): string | undefined {
  const empty = lines.length === 0;
  if (state === "failed") return t("shells.readFailed");
  if (state === "released") return t(empty ? "shells.released" : "shells.cutOff");
  if (shellIsRunning(shell)) return empty ? t("shells.noOutputYet") : undefined;
  return empty ? `${t("shells.noOutput")} · ${ending(t, shell)}` : ending(t, shell);
}

function FollowedShell({ shell }: { shell: SessionShell }) {
  const t = useT();
  const locale = useLocale();
  const command = useShellCommand(shell);
  const { retry, ...log } = useShellLog(shell);
  const reading = log.state === "reading";
  return (
    <OutputPage
      label={shell.title}
      command={command}
      lines={log.lines}
      status={
        reading ? (
          <SkeletonList variant="label" label={t("common.loading")} />
        ) : (
          <>
            {status(t, shell, log)}
            {log.state === "failed" && (
              <Button variant="ghost" size="sm" onClick={retry}>
                {t("common.retry")}
              </Button>
            )}
          </>
        )
      }
      actions={shellIsRunning(shell) && <ShellStopButton shell={shell} />}
      locale={locale}
    />
  );
}
