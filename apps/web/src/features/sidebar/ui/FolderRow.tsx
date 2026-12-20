import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { AgentRow } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { StatusDot } from "@/ui/atoms/status-dot";
import { PathLabel } from "@/ui/atoms/path-label";
import { Tooltip, Button } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { type WorkFolder } from "@/features/navigation/public/workIndex";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const pr = stylex.create({
  count: { fontVariantNumeric: "tabular-nums", lineHeight: 1, color: color.foregroundFaint },
  line: { display: "flex", minWidth: 0, alignItems: "center", gap: space.s1_5 },
  path: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  warn: { flexShrink: 0, color: color.warningSoftForeground },
  pending: { flexShrink: 0, fontWeight: weight.medium, color: color.warningSoftForeground },
  trailing: { display: "inline-flex", alignItems: "center", gap: space.s1_5 },
});

export function FolderRow({
  folder,
  active,
  open,
  count,
  pending,
  running,
  onToggle,
  onNewSession,
  canCreateSession,
}: {
  folder: WorkFolder;
  active: boolean;
  open: boolean;
  count: number;
  pending: number;
  running: boolean;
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
      onClick={() => onToggle()}
      render={(buttonProps) => (
        <Tooltip disabled={!showPath}>
          <button {...buttonProps} />
          <Tooltip.Content placement="right">
            <span dir="ltr" {...stylex.props(pr.path)}>
              {folder.path}
            </span>
          </Tooltip.Content>
        </Tooltip>
      )}
      aria-describedby={showPath ? pathId : undefined}
      aria-expanded={open}
      aria-label={folder.cwdMissing ? `${folder.name} — ${t("folder.row.missing")}` : undefined}
      trailing={
        !open && (
          <span {...stylex.props(pr.trailing)}>
            {pending > 0 && (
              <span {...stylex.props(pr.pending, typeStep.uiXs)}>
                {t("workIndex.row.pending", { count: pending })}
              </span>
            )}
            {pending === 0 && running && (
              <StatusDot tone="running" ring label={t("session.status.running")} />
            )}
            <span {...stylex.props(pr.count, typeStep.uiSm)}>{count}</span>
          </span>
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
              <Icon name="plus" size="sm" />
            </Button>
            <Tooltip.Content>
              {t("workIndex.row.newSession", { name: folder.name })}
            </Tooltip.Content>
          </Tooltip>
        )
      }
    >
      <span {...stylex.props(pr.line)}>
        <PathLabel suffix={folder.name} />
        {showPath && (
          <span id={pathId} dir="ltr" hidden>
            {folder.path}
          </span>
        )}
        {folder.cwdMissing && (
          <Icon name="alert" size="xs" className={stylex.props(pr.warn).className} />
        )}
      </span>
    </AgentRow>
  );
}
