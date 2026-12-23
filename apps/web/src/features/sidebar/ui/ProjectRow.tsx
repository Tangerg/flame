import * as stylex from "@stylexjs/stylex";
import { AgentRow } from "@/ui/agent/index";
import { chevron, Icon } from "@/ui/index";
import { Button, Tooltip } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { type WorkProject, type WorkSignal } from "@/features/navigation/public/workIndex";
import { WorkMark } from "./WorkMark";

export function ProjectRow({
  project,
  active,
  open,
  hasSessions,
  sessionsId,
  signal,
  onOpen,
  onToggle,
  onNewSession,
  canCreateSession,
}: {
  project: WorkProject;
  active: boolean;
  open: boolean;
  hasSessions: boolean;
  sessionsId: string;
  signal: WorkSignal | undefined;
  onOpen: () => void;
  onToggle: () => void;
  onNewSession: () => void;
  canCreateSession: boolean;
}) {
  const t = useT();
  return (
    <AgentRow
      active={active}
      aria-current={active ? "page" : undefined}
      onClick={onOpen}
      icon="blocks"
      revealOverflow
      leadingAction={
        hasSessions && (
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
              <Icon
                name="chevron-down"
                size="md"
                {...stylex.props(chevron.base, !open && chevron.shut)}
              />
            </Button>
            <Tooltip.Content>
              {t("workIndex.row.projectSessions", { name: project.name })}
            </Tooltip.Content>
          </Tooltip>
        )
      }
      trailing={signal && <WorkMark signal={signal} />}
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
              <Icon name="compose" size="sm" />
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
