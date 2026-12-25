import { useState } from "react";
import { Button, Icon, Tooltip } from "@flame/ui";
import { useCommandAction } from "@/features/command/public/commandAction";
import type { SessionShell } from "@/features/shells/application/sessionShells";
import { useShellsAccess } from "@/features/shells/application/shellsContext";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";

export function ShellStopButton({ shell }: { shell: SessionShell }) {
  const t = useT();
  const shells = useShellsAccess();
  const { busy, run } = useCommandAction({ fallback: t("shells.stopFailed") });
  const [accepted, setAccepted] = useState(false);
  // The command says itself when it has ended.
  const stopping = busy || accepted || shell.state === "stopping";
  const label = t(
    stopping ? "agent.runTree.action.cancelingNamed" : "agent.runTree.action.cancelNamed",
    { title: shell.title },
  );
  return (
    <Tooltip>
      <Button
        aria-label={label}
        isPending={stopping}
        onClick={() =>
          run(async () => {
            await shells.stop(shell);
            setAccepted(true);
          })
        }
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={iconGlyph("stop")} />
      </Button>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}
