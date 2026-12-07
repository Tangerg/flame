import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { AgentRow } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { StatusDot } from "@/ui/atoms/status-dot";
import { useT, type Translate } from "@/lib/i18n/index";
import { formatRelative } from "@/lib/i18n/relativeTime";
import { type WorkSession } from "@/features/navigation/public/workIndex";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { sessionIsRunning, sessionIsWaiting } from "@/features/navigation/public/workIndex";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
const sr = stylex.create({
  host: { position: "relative", userSelect: "none" },
  trailing: { display: "flex", flexShrink: 0, alignItems: "center", gap: space.s1_5 },
  favorite: { color: color.accentText },
  stamp: { lineHeight: 1, color: color.fgFaint, fontVariantNumeric: "tabular-nums" },
  waiting: { color: color.fgMuted },
});

interface Props {
  session: WorkSession;
  active: boolean;
  indented?: boolean;
  showTime?: boolean;
  onSelect: (id: string) => void;
}

function sessionAttention(t: Translate, session: WorkSession): string | undefined {
  if (sessionIsRunning(session)) return t("session.status.running");
  if (sessionIsWaiting(session)) return t("session.status.waiting");
  return undefined;
}

function SessionRowTrailing({
  session,
  showTime,
  when,
  status,
}: {
  session: WorkSession;
  showTime: boolean;
  when: string;
  status: string;
}) {
  const running = sessionIsRunning(session);
  if (!session.favorite && !running && !showTime) return null;
  return (
    <span {...stylex.props(sr.trailing)}>
      {session.favorite && (
        <Icon name="star" size="xs" className={stylex.props(sr.favorite).className} />
      )}
      {running ? (
        <StatusDot tone="running" ring label={status} />
      ) : (
        showTime && <span {...stylex.props(sr.stamp, typeStep.uiXs)}>{when}</span>
      )}
    </span>
  );
}

export function SessionRow({
  session,
  active,
  indented = false,
  showTime = true,
  onSelect,
}: Props) {
  const rowRef = useRef<HTMLButtonElement>(null);
  const t = useT();
  const attentionLabel = sessionAttention(t, session);
  const waiting = sessionIsWaiting(session);
  const when = formatRelative(session.time);
  const accessibleStatus = attentionLabel ? `${attentionLabel} · ${when}` : when;
  const title = sessionDisplayTitle(t, session.title);

  return (
    <SessionActionsMenu
      session={session}
      finalFocus={rowRef}
      renderTarget={(more) => (
        <div {...stylex.props(sr.host)}>
          <AgentRow
            ref={rowRef}
            onClick={() => onSelect(session.id)}
            aria-current={active ? "page" : undefined}
            aria-label={[
              title,
              session.favorite ? t("session.status.pinned") : undefined,
              accessibleStatus,
            ]
              .filter((part) => part !== undefined)
              .join(" — ")}
            active={active}
            indent={indented ? "nested" : "none"}
            revealOverflow
            look="quiet"
            detail={
              waiting ? <span {...stylex.props(sr.waiting)}>{attentionLabel}</span> : undefined
            }
            action={more}
            trailing={
              <SessionRowTrailing
                session={session}
                showTime={showTime && !waiting}
                when={when}
                status={accessibleStatus}
              />
            }
          >
            {title}
          </AgentRow>
        </div>
      )}
    />
  );
}
