import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { compareRuntimeInstants } from "@flame/runtime-client";
import { Card, PanelSection, vocab } from "@flame/ui";
import { color, layout, space, type as typeStep } from "@flame/ui/tokens.stylex";
import {
  type AgentSessionRootOutcome,
  sessionDisplayTitle,
  useAgentSessions,
} from "@/features/agent/public/session";
import {
  sessionIsRunning,
  sessionIsWaiting,
  useWorkAttention,
  useWorkIndex,
  useWorkIndexActions,
  type WorkSession,
} from "@/features/navigation/public/workIndex";
import { selectWorkspaceChat } from "@/features/workspace/public/navigation";
import { describeWorkspaceViews, useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { labelText, useT } from "@/lib/i18n/index";
import { formatRelative } from "@/lib/i18n/relativeTime";
import { AgentRow } from "@/ui/agent/index";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { DataError, Icon } from "@/ui/index";

const styles = stylex.create({
  overview: {
    display: "flex",
    alignItems: "flex-start",
    flexWrap: "wrap",
    gap: layout.contentGap,
  },
  panel: { minWidth: 0, padding: layout.cardPadding },
  activity: { flex: "3 1 24rem", gap: layout.sectionGap },
  tools: { flex: "2 1 16rem" },
  list: {
    display: "grid",
    gap: space.s0_5,
    listStyle: "none",
    marginBlock: 0,
    marginInline: "calc(-1 * var(--spacing) * 2)",
    padding: 0,
  },
  stamp: { color: color.muted, fontVariantNumeric: "tabular-nums" },
  empty: { margin: 0 },
});

const RECENT_RESULTS = 3;

function ProjectList({ children }: { children: ReactNode }) {
  return (
    <ul role="list" {...stylex.props(styles.list)}>
      {children}
    </ul>
  );
}

function ProjectTools({ projectId }: { projectId: string }) {
  const t = useT();
  const workspace = useWorkspace();
  const views = useWorkspaceViews().filter((view) => view.target === "project");
  if (views.length === 0) return null;
  const describe = describeWorkspaceViews(views, (view) => labelText(view.title, t));
  return (
    <Card {...stylex.props(styles.panel, styles.tools)}>
      <PanelSection title={t("projects.home.tools")}>
        <ProjectList>
          {views.map((view) => (
            <li key={view.id}>
              <AgentRow
                revealOverflow
                trailing={<Icon name="chevron-right" size="xs" {...stylex.props(vocab.muted)} />}
                onClick={({ currentTarget }) =>
                  workspace.navigation.openView(view.id, {
                    origin: currentTarget,
                    target: projectId,
                  })
                }
              >
                {describe(view).label}
              </AgentRow>
            </li>
          ))}
        </ProjectList>
      </PanelSection>
    </Card>
  );
}

function ProjectActivity({ projectId }: { projectId: string }) {
  const t = useT();
  const workspace = useWorkspace();
  const actions = useWorkIndexActions();
  const [, setReveal] = useTranscriptReveal();
  const catalog = useAgentSessions();
  const { recents, hidden } = useWorkIndex();
  const members = recents.filter((session) => session.projectId === projectId);
  const { pending, inputFailure, retry } = useWorkAttention([
    ...members,
    ...hidden.filter((session) => session.projectId === projectId),
  ]);

  const needsAttention = new Set(pending.map((item) => item.sessionId));
  const remaining = members.filter((session) => !needsAttention.has(session.id));
  const active = remaining.filter(
    (session) => sessionIsRunning(session) || sessionIsWaiting(session),
  );
  const idle = remaining.filter(
    (session) => !sessionIsRunning(session) && !sessionIsWaiting(session),
  );
  const completions = new Map<string, AgentSessionRootOutcome>();
  for (const session of catalog.data ?? []) {
    if (session.projectId === projectId && session.lastRootOutcome?.type === "completed") {
      completions.set(session.id, session.lastRootOutcome);
    }
  }
  const results = idle
    .flatMap((session) => {
      const run = completions.get(session.id);
      return run ? [{ session, run }] : [];
    })
    .sort((a, b) => compareRuntimeInstants(b.run.activityAt, a.run.activityAt))
    .slice(0, RECENT_RESULTS);
  const resultSessions = new Set(results.map(({ session }) => session.id));
  const others = idle.filter((session) => !resultSessions.has(session.id));

  const open = (sessionId: string, runId?: string) => {
    actions.selectSession(sessionId);
    selectWorkspaceChat(workspace, runId ? "hide-dock" : undefined);
    if (runId) setReveal?.({ kind: "runResult", sessionId, runId });
  };
  const sessionRow = (session: WorkSession, run?: AgentSessionRootOutcome) => {
    const status = sessionIsRunning(session)
      ? t("session.status.running")
      : sessionIsWaiting(session)
        ? t("session.status.waiting")
        : undefined;
    const time = run?.activityAt ?? session.time;
    return (
      <li key={session.id}>
        <AgentRow
          icon={run ? "circle-check" : "chat"}
          revealOverflow
          trailing={
            <span {...stylex.props(styles.stamp, typeStep.uiXs)}>
              {status ?? <time dateTime={time}>{formatRelative(time)}</time>}
            </span>
          }
          onClick={() => open(session.id, run?.runId)}
        >
          {sessionDisplayTitle(t, session.title)}
        </AgentRow>
      </li>
    );
  };

  return (
    <Card {...stylex.props(styles.panel, styles.activity)}>
      {(pending.length > 0 || inputFailure) && (
        <PanelSection title={t("workIndex.section.pending")}>
          {pending.length > 0 && (
            <ProjectList>
              {pending.map(({ id, title, detail, open }) => (
                <li key={id}>
                  <AgentRow
                    icon="bell"
                    revealOverflow
                    detail={<bdi>{detail}</bdi>}
                    onClick={({ currentTarget }) => open(currentTarget)}
                  >
                    {title}
                  </AgentRow>
                </li>
              ))}
            </ProjectList>
          )}
          {inputFailure && (
            <DataError
              failure={inputFailure}
              title={t("workIndex.pending.loadFailed")}
              sub=""
              size="compact"
              align="start"
              onRetry={() => void retry()}
            />
          )}
        </PanelSection>
      )}
      {active.length > 0 && (
        <PanelSection title={t("taskOverview.running")}>
          <ProjectList>{active.map((session) => sessionRow(session))}</ProjectList>
        </PanelSection>
      )}
      {results.length > 0 && (
        <PanelSection title={t("projects.home.recentResults")}>
          <ProjectList>{results.map(({ session, run }) => sessionRow(session, run))}</ProjectList>
        </PanelSection>
      )}
      {(others.length > 0 || members.length === 0 || catalog.isError) && (
        <PanelSection title={t("projects.home.sessions")}>
          {catalog.isError && (
            <DataError
              failure={catalog.error}
              size="compact"
              align="start"
              onRetry={() => void catalog.refetch()}
            />
          )}
          {others.length > 0 ? (
            <ProjectList>{others.map((session) => sessionRow(session))}</ProjectList>
          ) : members.length === 0 && !catalog.isError ? (
            catalog.isPending || catalog.isFetching ? (
              <p role="status" {...stylex.props(styles.empty)}>
                {t("common.loading")}
              </p>
            ) : (
              <p {...stylex.props(styles.empty, vocab.muted, typeStep.uiSm)}>
                {t("projects.home.noSessions")}
              </p>
            )
          ) : null}
        </PanelSection>
      )}
    </Card>
  );
}

export function ProjectOverview({ projectId }: { projectId: string }) {
  return (
    <div {...stylex.props(styles.overview)}>
      <ProjectActivity projectId={projectId} />
      <ProjectTools projectId={projectId} />
    </div>
  );
}
