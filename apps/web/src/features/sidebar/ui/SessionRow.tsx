import * as stylex from "@stylexjs/stylex";
import { useId, useRef } from "react";
import { NavRow, formatClock, formatDay, formatRelative } from "@flame/ui";
import { Icon, type IconName } from "@/ui/index";
import { useLocale, useT } from "@/lib/i18n/index";
import { sessionSignal, type WorkSession } from "@/features/navigation/public/workIndex";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { color, leading, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { SIGNAL_LABEL, WorkMark } from "./WorkMark";

const sr = stylex.create({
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
  onSelect: (id: string) => void;
}

export function SessionRow({ session, detail, note, active, indented = false, onSelect }: Props) {
  const rowRef = useRef<HTMLButtonElement>(null);
  const t = useT();
  const locale = useLocale();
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
        <div>
          <NavRow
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
            preview={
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
            }
            detail={detail && <bdi>{detail}</bdi>}
            note={signal ? undefined : note}
            action={more}
            trailing={signal && <WorkMark signal={signal} />}
          >
            {title}
          </NavRow>
          <span id={description} hidden>
            {[project, session.workspace.path, time].filter(Boolean).join(" — ")}
          </span>
        </div>
      )}
    />
  );
}
