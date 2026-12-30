import { iconGlyph } from "@/ui/icons/index";
import { NavRow, type NavRowProps } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import type { WorkProject, WorkSignal } from "@/features/navigation/public/workIndex";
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
}: {
  project: WorkProject;
  active: NavRowProps["active"];
  open: boolean;
  hasSessions: boolean;
  sessionsId: string;
  signal: WorkSignal | undefined;
  onOpen: () => void;
  onToggle: () => void;
  onNewSession: () => void;
}) {
  const t = useT();
  return (
    <NavRow
      active={active}
      aria-current={active ? "page" : undefined}
      onClick={onOpen}
      icon={iconGlyph("project")}
      toggle={
        hasSessions
          ? {
              label: t("workIndex.row.projectSessions", { name: project.name }),
              controls: sessionsId,
              open,
              onToggle,
            }
          : undefined
      }
      trailing={signal && <WorkMark signal={signal} />}
      action={{
        label: t("workIndex.row.newSession", { name: project.name }),
        icon: iconGlyph("compose"),
        onClick: onNewSession,
      }}
    >
      {project.name}
    </NavRow>
  );
}
