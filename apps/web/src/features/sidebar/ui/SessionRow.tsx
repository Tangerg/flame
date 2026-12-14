import * as stylex from "@stylexjs/stylex";
import { useId, useLayoutEffect, useRef } from "react";
import { formatClock, formatDay, isConcealed, Tooltip, vocab } from "@flame/ui";
import { AgentRow } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { StatusDot } from "@/ui/atoms/status-dot";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { type WorkSession } from "@/features/navigation/public/workIndex";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { sessionIsRunning, sessionIsWaiting } from "@/features/navigation/public/workIndex";
import { color, leading, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
const sr = stylex.create({
  host: { position: "relative", userSelect: "none" },
  labeledTitle: {
    display: "flex",
    alignItems: "baseline",
    justifyContent: "space-between",
    minInlineSize: 0,
    gap: space.s1_5,
  },
  qualifier: {
    maxInlineSize: "min(38%, 14ch)",
    flexShrink: 0,
    fontVariantNumeric: "tabular-nums",
  },
  status: { color: color.muted },
  preview: { display: "grid", gap: space.s1, lineHeight: leading.body },
  previewTitle: { fontWeight: weight.medium },
  metadata: { color: color.muted },
});

interface Props {
  session: WorkSession;
  qualifier?: string;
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

export function SessionRow({ session, qualifier, active, indented = false, onSelect }: Props) {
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
  const description = useId();
  const attentionLabel = sessionAttention(t, session);
  const running = sessionIsRunning(session);
  const title = sessionDisplayTitle(t, session.title);
  const project =
    session.projectName ?? t(session.projectId ? "projects.unknown" : "projects.move.none");
  const time =
    `${formatDay(locale, session.time)} ${formatClock(locale, session.time, "second")}`.trim();

  return (
    <SessionActionsMenu
      session={session}
      finalFocus={rowRef}
      renderTarget={(more) => (
        <div ref={hostRef} {...stylex.props(sr.host)}>
          <AgentRow
            ref={rowRef}
            data-work-session={session.id}
            onClick={() => onSelect(session.id)}
            aria-current={active ? "page" : undefined}
            aria-describedby={description}
            aria-label={[
              title,
              qualifier,
              session.favorite ? t("session.status.pinned") : undefined,
              attentionLabel || (running ? t("session.status.running") : undefined),
            ]
              .filter((part) => part !== undefined)
              .join(" — ")}
            active={active}
            indent={indented ? "nested" : "none"}
            render={(buttonProps) => (
              <Tooltip delay={500}>
                <button {...buttonProps} />
                <Tooltip.Content placement="right start" offset={8}>
                  <span {...stylex.props(sr.preview)}>
                    <bdi aria-hidden="true" {...stylex.props(sr.previewTitle)}>
                      {title}
                    </bdi>
                    <span {...stylex.props(sr.metadata, typeStep.uiXs)}>
                      <bdi>{project}</bdi>
                      {time && (
                        <>
                          {" "}
                          · <time dateTime={session.time}>{time}</time>
                        </>
                      )}
                    </span>
                    <bdi dir="ltr" {...stylex.props(sr.metadata, typeStep.uiXs)}>
                      {session.workspacePath}
                    </bdi>
                  </span>
                </Tooltip.Content>
              </Tooltip>
            )}
            look="quiet"
            action={more}
            keepTrailing
            trailing={
              attentionLabel ? (
                <span {...stylex.props(sr.status, typeStep.uiXs)}>{attentionLabel}</span>
              ) : running ? (
                <StatusDot tone="running" ring label={t("session.status.running")} />
              ) : (
                indented && session.favorite && <Icon name="pin" size="xs" />
              )
            }
          >
            {qualifier ? (
              <span {...stylex.props(sr.labeledTitle)}>
                <bdi dir="auto" {...stylex.props(vocab.truncate)}>
                  {title}
                </bdi>
                <span
                  dir="rtl"
                  {...stylex.props(sr.qualifier, sr.metadata, typeStep.uiXs, vocab.truncate)}
                >
                  <bdi dir="auto">{qualifier}</bdi>
                </span>
              </span>
            ) : (
              title
            )}
          </AgentRow>
          <span id={description} hidden>
            {[project, session.workspacePath, time].filter(Boolean).join(" — ")}
          </span>
        </div>
      )}
    />
  );
}
