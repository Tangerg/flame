import * as stylex from "@stylexjs/stylex";
import { useDebouncedValue } from "@tanstack/react-pacer";
import { useId, useMemo, useSyncExternalStore } from "react";
import { formatClock, formatDay, formatRelative, vocab } from "@flame/ui";
import { color, leading, space, type } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import {
  fetchAgentSessionSummary,
  isSessionHidden,
  useActiveSession,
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
import { useWorkspaceListFiles } from "@/features/workspace/public/queries";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useLocale, useT } from "@/lib/i18n/index";
import { failureMessage } from "@/lib/diagnostics";
import { basename, splitFilePath } from "@/lib/path";

const FILE_LIMIT = 12;
const RECENT_SESSIONS = 5;
const styles = stylex.create({
  notice: {
    display: "grid",
    gap: space.s0_5,
    paddingInline: space.s2,
    paddingBlockEnd: space.s2,
    color: color.fgMuted,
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
  detail: { color: color.fgMuted },
  stamp: { flexShrink: 0, color: color.fgMuted, whiteSpace: "nowrap" },
});

export function useWorkbenchSearch(open: boolean, query: string) {
  const t = useT();
  const locale = useLocale();
  const runtime = useRuntime();
  const workspace = useWorkspace();
  const agent = useAgent();
  const { messages } = useNotifications();
  const descriptionId = useId();
  const { connection, endpoint } = runtime;
  const generation = useSyncExternalStore(
    connection.subscribeConnection,
    connection.connectionGeneration,
  );
  const available = useRuntimeCommandsAvailable() && generation !== null;
  const active = useActiveSession();
  const cwd = active?.workspace.availability === "available" ? active.workspace.path : undefined;
  const sessions = useAgentSessions();
  const hiddenSessions = useHiddenSessions();
  const projects = useProjects();
  const searchSessions = open && available;
  const term = query.trim();
  const showRecents = term === "";
  const catalog = useMemo(() => {
    if (!searchSessions) return undefined;
    const all = sessions.data ?? [];
    const matches = showRecents
      ? all.filter((session) => !isSessionHidden(session, hiddenSessions))
      : all;
    return workbenchSessionCatalog(matches, projects.data ?? [], t);
  }, [searchSessions, sessions.data, projects.data, hiddenSessions, showRecents, t]);
  const [settledQuery] = useDebouncedValue(term, { wait: 160 });
  const fileScope = open && available && cwd && term;
  const fileQuery =
    fileScope && term === settledQuery ? { cwd, nameQuery: term, limit: FILE_LIMIT } : undefined;
  const files = useWorkspaceListFiles(fileQuery);
  const filePage = fileQuery ? files.data : undefined;
  const searchingFiles = Boolean(fileScope && (!fileQuery || files.isPending));
  const searchingSessions = open && available && sessions.isPending;
  const pending = searchingSessions || searchingFiles;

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
  const openFile = async (path: string, origin?: HTMLElement) => {
    if (!active || !currentRuntime() || agent.getActiveSessionId() !== active.id) {
      warn(t("workbenchSearch.scopeChanged"));
      return;
    }
    try {
      const current = await fetchAgentSessionSummary(active.id);
      if (
        !currentRuntime() ||
        agent.getActiveSessionId() !== active.id ||
        current?.workspace.availability !== "available" ||
        current.workspace.path !== cwd
      ) {
        warn(t("workbenchSearch.scopeChanged"));
        return;
      }
      openWorkspaceFile(workspace, path, undefined, origin);
    } catch (error) {
      warn(t("workbenchSearch.scopeChanged"), failureMessage(error));
    }
  };

  const sessionItems = catalog
    ? catalog.matches(term, RECENT_SESSIONS).map((session) => {
        const project =
          session.project ?? t(session.projectId ? "projects.unknown" : "projects.move.none");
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
                {project} · <bdi>{session.workspace}</bdi>
              </span>
            </span>
          ),
        };
      })
    : [];
  const fileItems = (filePage?.data ?? []).map(({ name, path }) => ({
    key: `file:${path}`,
    onSelect: (origin?: HTMLElement) => void openFile(path, origin),
    children: (
      <span {...stylex.props(styles.row)}>
        <bdi {...stylex.props(styles.title)}>{name}</bdi>
        <bdi title={path} {...stylex.props(styles.detail, type.uiXs, vocab.truncate)}>
          {splitFilePath(path).directory || t("composer.mention.root")}
        </bdi>
      </span>
    ),
  }));
  const address = generation?.endpoint ?? endpoint.currentRuntimeEndpoint();
  const trusted = endpoint.trustedRuntime();
  const runtimeLabel = trusted?.endpoint === address ? trusted.name : address;
  const projectLabel = projects.data?.find((project) => project.id === active?.projectId)?.name;
  const folderLabel = cwd && [projectLabel, basename(cwd)].filter(Boolean).join(" · ");
  const outcomes = !available
    ? t("runtime.connection.unavailable")
    : sessions.isError
      ? t("workbenchSearch.sessionsFailed")
      : fileQuery && files.isError
        ? t("workbenchSearch.filesFailed")
        : filePage?.nextCursor || filePage?.coverage.budgetExhausted
          ? t("workbenchSearch.partialFiles")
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
        <div id={descriptionId}>
          {t("workbenchSearch.runtimeScope", { runtime: runtimeLabel })}
          {" · "}
          <span title={cwd}>
            {folderLabel
              ? t("workbenchSearch.fileScope", { folder: folderLabel })
              : t("workbenchSearch.noWorkspace")}
          </span>
        </div>
        <div role="status">{outcomes ?? (pending ? t("common.loading") : null)}</div>
      </div>
    ),
  };
}
