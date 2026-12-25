import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { Button, Icon, Tooltip, vocab } from "@flame/ui";
import { builtinToolName } from "@/features/agent/public/messagePresentation";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { ToolStatusMarks } from "@/features/chat/tools/ui/ToolRowParts";
import {
  openShellOutput,
  shellIsRunning,
  ShellStopButton,
  useSessionShell,
  type SessionShell,
} from "@/features/shells/public/shells";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { reveal } from "@/ui/index";

/** What the row of a command says once the command runs on by itself. */
export function useBackgroundCommand(
  tool: ToolCall,
): { status?: ReactNode; controls?: ReactNode } | undefined {
  const page = builtinToolName(tool) === "shell" ? tool.outputPage : undefined;
  const shell = useSessionShell(page?.shellId);
  if (!shell) return undefined;
  return {
    status: page?.status === "still running" ? <BackgroundStatus shell={shell} /> : undefined,
    controls: <BackgroundControls shell={shell} />,
  };
}

function BackgroundStatus({ shell }: { shell: SessionShell }) {
  const t = useT();
  if (shell.state === "lost") return <ToolStatusMarks status="unknown" />;
  if (shell.exitCode === 0) return null;
  const failed = shell.exitCode !== undefined;
  return (
    <span {...stylex.props(vocab.hold, failed ? vocab.danger : vocab.muted)}>
      {shellIsRunning(shell)
        ? t("shells.running")
        : failed
          ? t("tool.meta.exit", { code: shell.exitCode })
          : t("tool.meta.stopped")}
    </span>
  );
}

function BackgroundControls({ shell }: { shell: SessionShell }) {
  const t = useT();
  const workspace = useWorkspace();
  const label = t("shells.open");
  return (
    <>
      <Tooltip>
        <Button
          data-reveal="hover"
          aria-label={`${label} · ${shell.title}`}
          onClick={({ currentTarget }) => openShellOutput(workspace, shell, currentTarget)}
          className={stylex.props(reveal.shown).className}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={iconGlyph("panel-r")} />
        </Button>
        <Tooltip.Content>{label}</Tooltip.Content>
      </Tooltip>
      {shellIsRunning(shell) && <ShellStopButton shell={shell} />}
    </>
  );
}
