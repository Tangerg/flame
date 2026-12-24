import * as stylex from "@stylexjs/stylex";
import { useId, useMemo, useSyncExternalStore } from "react";
import { FileIcon, FileName, formatClock, formatDay, formatRelative, vocab } from "@flame/ui";
import { color, leading, space, type } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import {
  fetchAgentSessionSummary,
  isBlankSession,
  isSessionHidden,
  sessionPlace,
  useActivePlace,
  useActiveSessionId,
  useAgentSessions,
  useHiddenSessions,
} from "@/features/agent/public/session";
import { workbenchSessionCatalog } from "@/features/command/menu/application/sessionMatches";
import { useRuntime } from "@/features/connection/public/runtime";
import {
  runtimeCommandsAvailable,
  useRuntimeCommandsAvailable,
} from "@/features/connection/public/serviceStatus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useProjects } from "@/features/projects/public/projects";
import { openWorkspaceFile } from "@/features/workspace/public/navigation";
import { useWorkspaceFileSearch } from "@/features/workspace/public/queries";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useLocale, useT } from "@/lib/i18n/index";
import { failureMessage } from "@/lib/diagnostics";

// More are asked for than are shown, so a longer query narrows them before it is answered.
const FILE_MATCHES = 60;
const FILE_ROWS = 12;
const RECENT_SESSIONS = 5;
const styles = stylex.create({
  notice: {
    display: "grid",
    gap: space.s0_5,
    paddingInline: space.s2,
    // The status region stays mounted so its updates are announced; it takes room only when it speaks.
    paddingBlockEnd: { default: 0, ":has(> :not(:empty))": space.s2 },
    color: color.muted,
  },
  row: {
    flex: 1,
    minWidth: 0,
    display: "grid",
    gap: space.s0_5,
  },
  heading: {
    display: "flex",
    alignItems: "baseline",
    gap: space.s2,
  },
  title: {
    flex: 1,
    minWidth: 0,
    overflowWrap: "anywhere",
    lineHeight: leading.snug,
  },
  detail: { color: color.muted },
  stamp: { flexShrink: 0, color: color.muted, whiteSpace: "nowrap" },
});

export function useWorkbenchSearch(open: boolean, query: string) {
  const t = useT();
  const locale = useLocale();
  const runtime = useRuntime();
  const workspace = useWorkspace();
  const agent = useAgent();
  const { messages } = useNotifications();
  const descriptionId = useId();
  const { connection } = runtime;
  const generation = useSyncExternalStore(
    connection.subscribeConnection,
    connection.connectionGeneration,
  );
  const available = useRuntimeCommandsAvailable() && generation !== null;
  const activeSessionId = useActiveSessionId();
  const workspaceId = useActivePlace()?.folder?.workspaceId;
  const sessions = useAgentSessions();
  const hiddenSessions = useHiddenSessions();
  const projects = useProjects();
  const searchSessions = open && available;
  const term = query.trim();
  const showRecents = term === "";
  const catalog = useMemo(() => {
    if (!searchSessions) return undefined;
    const matches = (sessions.data ?? []).filter(
      (session) =>
        !isBlankSession(session) && !(showRecents && isSessionHidden(session, hiddenSessions)),
    );
    return workbenchSessionCatalog(matches, projects.data ?? [], t);
  }, [searchSessions, sessions.data, projects.data, hiddenSessions, showRecents, t]);
  const files = useWorkspaceFileSearch(
    workspaceId,
    open && available && workspaceId && term ? term : undefined,
    FILE_MATCHES,
  );
  const pending = (open && available && sessions.isPending) || files.isPending;

  const currentRuntime = () =>
    generation !== null &&
    connection.connectionGeneration() === generation &&
    runtimeCommandsAvailable(runtime);
  const warn = (message: string, description?: string) =>
    messages.notify("warn", message, { source: "search", description });
  const selectSession = async (id: string) => {
    if (!currentRuntime()) {
      warn(t("workbenchSearch.scopeChanged"));
      return;
    }
    const request = new AbortController();
    const unsubscribe = connection.subscribeConnection(() => {
      if (!currentRuntime()) request.abort();
    });
    try {
      const outcome = await agent.openExistingAgentSession(id, request.signal);
      if (outcome === "missing") warn(t("workbenchSearch.sessionUnavailable"));
    } catch (error) {
      if (!request.signal.aborted)
        warn(t("workbenchSearch.sessionUnavailable"), failureMessage(error));
    } finally {
      unsubscribe();
    }
  };
  const currentFolder = async () => {
    const samePage = () => currentRuntime() && agent.getActiveSessionId() === activeSessionId;
    if (!samePage()) return false;
    // Only the page itself can move a draft. Any client can move a Session.
    if (!activeSessionId) return true;
    const session = await fetchAgentSessionSummary(activeSessionId);
    return samePage() && !!session && sessionPlace(session).folder?.workspaceId === workspaceId;
  };
  const openFile = async (path: string, origin?: HTMLElement) => {
    try {
      if (await currentFolder()) openWorkspaceFile(workspace, path, undefined, origin);
      else warn(t("workbenchSearch.scopeChanged"));
    } catch (error) {
      warn(t("workbenchSearch.scopeChanged"), failureMessage(error));
    }
  };

  const sessionItems = catalog
    ? catalog.matches(term, RECENT_SESSIONS).map((session) => {
        const project = session.project ?? (session.projectId ? t("projects.unknown") : undefined);
        const exactTime =
          `${formatDay(locale, session.time)} ${formatClock(locale, session.time, "second")}`.trim();
        return {
          key: `session:${session.id}`,
          onSelect: () => void selectSession(session.id),
          children: (
            <span {...stylex.props(styles.row)}>
              <span {...stylex.props(styles.heading)}>
                <span {...stylex.props(styles.title)}>{session.title}</span>
                <time
                  dateTime={session.time}
                  title={exactTime}
                  {...stylex.props(styles.stamp, type.uiXs)}
                >
                  {session.repeatedTitle ? exactTime : formatRelative(locale, session.time)}
                </time>
              </span>
              <span
                title={session.path}
                {...stylex.props(styles.detail, type.uiXs, vocab.truncate)}
              >
                {project && `${project} · `}
                <bdi>{session.workspace}</bdi>
              </span>
            </span>
          ),
        };
      })
    : [];
  const found = files.entries?.filter(({ kind }) => kind !== "directory").slice(0, FILE_ROWS);
  const fileItems = (found ?? []).map(({ path }) => ({
    key: `file:${path}`,
    onSelect: (origin?: HTMLElement) => void openFile(path, origin),
    children: (
      <>
        <FileIcon path={path} />
        <FileName path={path} />
      </>
    ),
  }));
  const outcomes = !available
    ? t("runtime.connection.unavailable")
    : sessions.isError
      ? t("workbenchSearch.sessionsFailed")
      : files.error
        ? t("workbenchSearch.filesFailed")
        : undefined;

  return {
    descriptionId,
    pending,
    unavailable: !available || !!outcomes,
    sessions: {
      key: "sessions",
      label: t(term ? "workbenchSearch.sessions" : "workbenchSearch.recent"),
      items: sessionItems,
    },
    files: { key: "files", label: t("workbenchSearch.files"), items: fileItems },
    notice: (
      <div {...stylex.props(styles.notice, type.uiXs)}>
        {!workspaceId && term && <div id={descriptionId}>{t("workbenchSearch.noWorkspace")}</div>}
        <div role="status">{outcomes ?? (pending ? t("common.loading") : null)}</div>
      </div>
    ),
  };
}
