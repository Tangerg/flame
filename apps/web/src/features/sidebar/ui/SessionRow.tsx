import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, useRef } from "react";
import { motion } from "motion/react";
import { formatClock, formatDay, formatRelative, isConcealed, Tooltip } from "@flame/ui";
import { AgentRow } from "@/ui/agent/index";
import { Icon, type IconName } from "@/ui/index";
import { useMotion } from "@/lib/motion";
import { useLocale, useT } from "@/lib/i18n/index";
import { sessionSignal, type WorkSession } from "@/features/navigation/public/workIndex";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { color, leading, space, surface, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { SIGNAL_LABEL, WorkMark } from "./WorkMark";

// Base UI marks the row for its context menu, and the More button for its own.
const MENU_OPEN = ":is([data-popup-open], :has([aria-haspopup][aria-expanded=true]))" as const;

const sr = stylex.create({
  host: {
    position: "relative",
    userSelect: "none",
    "--row-ink": { default: null, [MENU_OPEN]: color.foreground },
    "--row-fill": { default: null, [MENU_OPEN]: surface.navHover },
  },
  card: {
    display: "grid",
    inlineSize: "calc(var(--spacing) * 64)",
    maxInlineSize: "100%",
    gap: space.s1,
    paddingBlock: space.s0_5,
    lineHeight: leading.body,
  },
  heading: { display: "flex", alignItems: "baseline", gap: space.s3 },
  title: {
    display: "-webkit-box",
    flex: 1,
    minInlineSize: 0,
    overflow: "hidden",
    fontWeight: weight.medium,
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
  },
  time: { flexShrink: 0, color: color.foregroundFaint },
  fact: { display: "flex", alignItems: "center", gap: space.s1_5, color: color.muted },
  text: { minInlineSize: 0, overflowWrap: "anywhere" },
});

function Fact({ icon, children }: { icon: IconName; children: string }) {
  return (
    <span {...stylex.props(sr.fact, typeStep.uiXs)}>
      <Icon name={icon} size="xs" />
      <bdi {...stylex.props(sr.text)}>{children}</bdi>
    </span>
  );
}

interface Props {
  session: WorkSession;
  detail?: string;
  note?: string;
  active: boolean;
  indented?: boolean;
  /** Identifies the order of the list, so a row slides only when activity moves it. */
  order: string;
  onSelect: (id: string) => void;
}

export function SessionRow({
  session,
  detail,
  note,
  active,
  indented = false,
  order,
  onSelect,
}: Props) {
  const hostRef = useRef<HTMLDivElement>(null);
  const rowRef = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    const host = hostRef.current;
    const index = host?.closest('[data-slot="work-index"]');
    if (!host || !index) return;
    const doc = host.ownerDocument;
    return () => {
      if (!host.contains(doc.activeElement)) return;
      // Pinning can replace the focused row with the same Session in another section.
      queueMicrotask(() => {
        if (host.isConnected || !index.isConnected || doc.activeElement !== doc.body) return;
        const rows = index.querySelectorAll<HTMLButtonElement>(
          `[data-work-session="${CSS.escape(session.id)}"]`,
        );
        [...rows].find((row) => !isConcealed(row))?.focus();
      });
    };
  }, [session.id]);
  const t = useT();
  const locale = useLocale();
  const { disclosureTransition } = useMotion();
  const description = useId();
  const signal = sessionSignal(session);
  const status = signal && t(SIGNAL_LABEL[signal]);
  const title = sessionDisplayTitle(t, session.title);
  const name = [title, detail ?? note].filter(Boolean).join(" — ");
  const project = session.projectName ?? (session.projectId ? t("projects.unknown") : undefined);
  const time = `${formatDay(locale, session.time)} ${formatClock(locale, session.time)}`.trim();

  return (
    <SessionActionsMenu
      session={session}
      displayName={name}
      finalFocus={rowRef}
      renderTarget={(more) => (
        <motion.div
          ref={hostRef}
          layout="position"
          layoutDependency={order}
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={disclosureTransition}
          {...stylex.props(sr.host)}
        >
          <AgentRow
            ref={rowRef}
            data-work-session={indented ? undefined : session.id}
            data-group-session={indented ? session.id : undefined}
            onClick={() => onSelect(session.id)}
            aria-current={active ? "page" : undefined}
            aria-describedby={description}
            aria-label={[
              name,
              session.preferences.favorite ? t("session.status.pinned") : undefined,
              status,
            ]
              .filter((part) => part !== undefined)
              .join(" — ")}
            active={active}
            indent={indented ? "nested" : "none"}
            render={(buttonProps) => (
              <Tooltip delay={500}>
                <button {...buttonProps} />
                <Tooltip.Content placement="right start" offset={8}>
                  <span {...stylex.props(sr.card)}>
                    <span {...stylex.props(sr.heading)}>
                      <bdi aria-hidden="true" {...stylex.props(sr.title)}>
                        {title}
                      </bdi>
                      <time dateTime={session.time} {...stylex.props(sr.time, typeStep.uiXs)}>
                        {formatRelative(locale, session.time)}
                      </time>
                    </span>
                    {project && <Fact icon="project">{project}</Fact>}
                    {session.workspace.path && <Fact icon="folder">{session.workspace.path}</Fact>}
                  </span>
                </Tooltip.Content>
              </Tooltip>
            )}
            detail={detail && <bdi>{detail}</bdi>}
            note={signal ? undefined : note}
            action={more}
            trailing={signal && <WorkMark signal={signal} />}
          >
            {title}
          </AgentRow>
          <span id={description} hidden>
            {[project, session.workspace.path, time].filter(Boolean).join(" — ")}
          </span>
        </motion.div>
      )}
    />
  );
}
