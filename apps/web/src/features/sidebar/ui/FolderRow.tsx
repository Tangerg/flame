import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { AgentRow } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { PathLabel } from "@/ui/atoms/path-label";
import { Tooltip, Button } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { type WorkFolder, type WorkSignal } from "@/features/navigation/public/workIndex";
import { color } from "@flame/ui/tokens.stylex";
import { WorkMark } from "./WorkMark";
const styles = stylex.create({
  path: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  missing: { color: color.warningSoftForeground },
});

export function FolderRow({
  folder,
  active,
  open,
  signal,
  onToggle,
  onNewSession,
  canCreateSession,
}: {
  folder: WorkFolder;
  active: boolean;
  open: boolean;
  signal: WorkSignal | undefined;
  onToggle: () => void;
  onNewSession: (folder: WorkFolder) => void;
  canCreateSession: boolean;
}) {
  const t = useT();
  const pathId = useId();
  const showPath = !!folder.path && folder.name !== folder.path;
  return (
    <AgentRow
      icon={open ? "folder-open" : "folder"}
      active={active}
      expanded={open}
      onClick={() => onToggle()}
      render={(buttonProps) => (
        <Tooltip disabled={!showPath} delay={500}>
          <button {...buttonProps} />
          <Tooltip.Content placement="right">
            <span dir="ltr" {...stylex.props(styles.path)}>
              {folder.path}
            </span>
          </Tooltip.Content>
        </Tooltip>
      )}
      aria-describedby={showPath ? pathId : undefined}
      aria-label={folder.cwdMissing ? `${folder.name} — ${t("folder.row.missing")}` : undefined}
      trailing={
        folder.cwdMissing ? (
          <Icon name="alert" size="sm" {...stylex.props(styles.missing)} />
        ) : (
          signal && <WorkMark signal={signal} />
        )
      }
      action={
        !folder.cwdMissing &&
        canCreateSession && (
          <Tooltip>
            <Button
              data-chrome-focus=""
              aria-label={t("workIndex.row.newSession", { name: folder.name })}
              onClick={() => onNewSession(folder)}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon name="compose" size="sm" />
            </Button>
            <Tooltip.Content>
              {t("workIndex.row.newSession", { name: folder.name })}
            </Tooltip.Content>
          </Tooltip>
        )
      }
    >
      <PathLabel suffix={folder.name} />
      {showPath && (
        <span id={pathId} dir="ltr" hidden>
          {folder.path}
        </span>
      )}
    </AgentRow>
  );
}
