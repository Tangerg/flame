import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { AgentRow } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { StatusDot } from "@/ui/atoms/status-dot";
import { IconButton } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { type WorkProject } from "@/features/navigation/public/workIndex";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const pr = stylex.create({
  row: {
    display: "grid",
    gridTemplateColumns: "var(--density-row-height) minmax(0, 1fr)",
    alignItems: "center",
  },
  lead: { justifySelf: "center" },
  name: { paddingInlineStart: space.s0_5 },
  count: { fontVariantNumeric: "tabular-nums", lineHeight: 1, color: color.fgFaint },
  waiting: { flexShrink: 0, fontWeight: weight.medium, color: color.warning },
  trailing: { display: "inline-flex", alignItems: "center", gap: space.s1_5 },
});

export function ProjectRow({
  project,
  active,
  open,
  count,
  sessionsId,
  waiting,
  running,
  onOpen,
  onToggle,
  onNewSession,
  canCreateSession,
}: {
  project: WorkProject;
  active: boolean;
  open: boolean;
  count: number;
  sessionsId: string;
  waiting: number;
  running: boolean;
  onOpen: () => void;
  onToggle: () => void;
  onNewSession: () => void;
  canCreateSession: boolean;
}) {
  const t = useT();
  return (
    <div {...stylex.props(pr.row)}>
      {count > 0 ? (
        <IconButton
          icon={iconGlyph(open ? "chevron-down" : "chevron-right")}
          size="sm"
          quiet
          styles={pr.lead}
          data-chrome-focus=""
          aria-label={t("workIndex.row.projectSessions", { name: project.name })}
          aria-controls={sessionsId}
          aria-expanded={open}
          onClick={onToggle}
        />
      ) : (
        <Icon name="blocks" size="md" {...stylex.props(pr.lead)} />
      )}
      <AgentRow
        active={active}
        aria-current={active ? "page" : undefined}
        onClick={onOpen}
        styles={pr.name}
        revealOverflow
        keepActionVisible
        trailing={
          !open &&
          count > 0 && (
            <span {...stylex.props(pr.trailing)}>
              {waiting > 0 && (
                <span {...stylex.props(pr.waiting, typeStep.uiXs)}>
                  {t("workIndex.row.waiting", { count: waiting })}
                </span>
              )}
              {waiting === 0 && running && (
                <StatusDot tone="running" ring label={t("session.status.running")} />
              )}
              <span {...stylex.props(pr.count, typeStep.uiSm)}>{count}</span>
            </span>
          )
        }
        action={
          <IconButton
            icon={iconGlyph("plus")}
            size="sm"
            quiet
            data-chrome-focus=""
            aria-label={t("workIndex.row.newSession", { name: project.name })}
            disabled={!canCreateSession}
            onClick={onNewSession}
          />
        }
      >
        {project.name}
      </AgentRow>
    </div>
  );
}
