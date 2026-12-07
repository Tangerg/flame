import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef } from "react";
import { isConcealed } from "@flame/ui";
import { AgentRow } from "@/ui/agent/index";
import { StatusDot } from "@/ui/atoms/status-dot";
import { useT, type Translate } from "@/lib/i18n/index";
import { formatRelative } from "@/lib/i18n/relativeTime";
import { type WorkSession } from "@/features/navigation/public/workIndex";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { sessionIsRunning, sessionIsWaiting } from "@/features/navigation/public/workIndex";
import { color, type as typeStep } from "@flame/ui/tokens.stylex";
const sr = stylex.create({
  host: { position: "relative", userSelect: "none" },
  status: { color: color.fgMuted },
});

interface Props {
  session: WorkSession;
  active: boolean;
  indented?: boolean;
  onSelect: (id: string) => void;
}

function sessionAttention(t: Translate, session: WorkSession): string | undefined {
  if (sessionIsWaiting(session)) return t("session.status.waiting");
  if (session.unreadOutcome?.kind === "failure") return t("session.status.failure");
  if (session.childFailures?.length) return t("session.status.childFailure");
  if (session.pendingReviews) return t("session.status.review");
  if (session.unreadOutcome?.kind === "result") return t("session.status.newResult");
  return undefined;
}

export function SessionRow({
  session,
  active,
  indented = false,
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
  const attentionLabel = sessionAttention(t, session);
  const running = sessionIsRunning(session);
  const title = sessionDisplayTitle(t, session.title);

  return (
    <SessionActionsMenu
      session={session}
      finalFocus={rowRef}
      renderTarget={(more) => (
        <div ref={hostRef} {...stylex.props(sr.host)}>
          <AgentRow
            ref={rowRef}
            data-work-session={indented ? undefined : session.id}
            onClick={() => onSelect(session.id)}
            aria-current={active ? "page" : undefined}
            aria-label={[
              title,
              session.favorite ? t("session.status.pinned") : undefined,
              attentionLabel || (running ? t("session.status.running") : undefined),
              formatRelative(session.time),
            ]
              .filter((part) => part !== undefined)
              .join(" — ")}
            active={active}
            indent={indented ? "nested" : "none"}
            revealOverflow
            look="quiet"
            action={more}
            trailing={
              attentionLabel ? (
                <span {...stylex.props(sr.status, typeStep.uiXs)}>{attentionLabel}</span>
              ) : (
                running && (
                  <StatusDot tone="running" ring label={t("session.status.running")} />
                )
              )
            }
          >
            {title}
          </AgentRow>
        </div>
      )}
    />
  );
}
