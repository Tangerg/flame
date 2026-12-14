import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { AgentRow } from "@/ui/agent/index";
import { StatusDot } from "@/ui/atoms/status-dot";
import { Button, Tooltip, Icon } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { type WorkProject } from "@/features/navigation/public/workIndex";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const pr = stylex.create({
  count: { fontVariantNumeric: "tabular-nums", lineHeight: 1, color: color.foregroundFaint },
  pending: { flexShrink: 0, fontWeight: weight.medium, color: color.warningSoftForeground },
  trailing: { display: "inline-flex", alignItems: "center", gap: space.s1_5 },
});

export function ProjectRow({
  project,
  shown,
  containsActiveSession,
  open,
  count,
  sessionsId,
  pending,
  running,
  onOpen,
  onToggle,
  onNewSession,
  canCreateSession,
}: {
  project: WorkProject;
  shown: boolean;
  containsActiveSession: boolean;
  open: boolean;
  count: number;
  sessionsId: string;
  pending: number;
  running: boolean;
  onOpen: () => void;
  onToggle: () => void;
  onNewSession: () => void;
  canCreateSession: boolean;
}) {
  const t = useT();
  return (
    <AgentRow
      active={shown || (!open && containsActiveSession)}
      aria-current={shown ? "page" : undefined}
      onClick={onOpen}
      icon="blocks"
      revealOverflow
      leadingAction={
        count > 0 && (
          <Tooltip>
            <Button
              data-chrome-focus=""
              aria-label={t("workIndex.row.projectSessions", { name: project.name })}
              aria-controls={sessionsId}
              aria-expanded={open}
              onClick={onToggle}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={iconGlyph(open ? "chevron-down" : "chevron-right")} size="sm" />
            </Button>
            <Tooltip.Content>
              {t("workIndex.row.projectSessions", { name: project.name })}
            </Tooltip.Content>
          </Tooltip>
        )
      }
      trailing={
        !open &&
        count > 0 && (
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
        canCreateSession && (
          <Tooltip>
            <Button
              data-chrome-focus=""
              aria-label={t("workIndex.row.newSession", { name: project.name })}
              onClick={onNewSession}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={iconGlyph("plus")} size="sm" />
            </Button>
            <Tooltip.Content>
              {t("workIndex.row.newSession", { name: project.name })}
            </Tooltip.Content>
          </Tooltip>
        )
      }
    >
      {project.name}
    </AgentRow>
  );
}
