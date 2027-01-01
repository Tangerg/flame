import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { FileResult, RecordExcerpt, RecordSummary, RecordTime, vocab } from "@flame/ui";
import { color, space, type } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import {
  isBlankSession,
  isSessionHidden,
  sessionDisplayTitle,
  useActivePlace,
  useActiveSessionId,
  useAgentSessions,
  useHiddenSessions,
} from "@/features/agent/public/session";
import { useMessageSearch } from "@/features/command/menu/application/messageSearch";
import { workbenchSessionCatalog } from "@/features/command/menu/application/sessionMatches";
import { useRuntime, useRuntimeProcess } from "@/features/connection/public/runtime";
import {
  runtimeCommandsAvailable,
  useRuntimeCommandsAvailable,
} from "@/features/connection/public/serviceStatus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useProjects } from "@/features/projects/public/projects";
import { openWorkspaceFile } from "@/features/workspace/public/navigation";
import { useWorkspaceFileSearch } from "@/features/workspace/public/queries";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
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
  place: { display: "block", minWidth: 0 },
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
  const process = useRuntimeProcess();
  const available = useRuntimeCommandsAvailable();
  const activeSessionId = useActiveSessionId();
  const workspaceId = useActivePlace()?.folder?.workspaceId;
  const sessions = useAgentSessions();
  const hiddenSessions = useHiddenSessions();
  const projects = useProjects();
  const searchSessions = open && available;
  const term = query.trim();
  const showRecents = term === "";
  const catalog = searchSessions
    ? workbenchSessionCatalog(
        (sessions.data ?? []).filter(
          (session) =>
            !isBlankSession(session) && !(showRecents && isSessionHidden(session, hiddenSessions)),
        ),
        projects.data ?? [],
        t,
      )
    : undefined;
  const files = useWorkspaceFileSearch(
    workspaceId,
    open && available && workspaceId && term ? term : undefined,
    FILE_MATCHES,
  );
  const found = useMessageSearch(open && available && term ? term : undefined);
  const openSource = useOpenReferenceSource();
  const pending = (open && available && sessions.isPending) || files.isPending || found.isPending;

  const currentRuntime = () =>
    connection.process() === process && runtimeCommandsAvailable(runtime);
  const warn = (message: string, description?: string) =>
    messages.notify("warn", message, { source: "search", description });
  const whileConnected = (go: (signal: AbortSignal) => Promise<void>) => {
    if (!currentRuntime()) {
      warn(t("workbenchSearch.scopeChanged"));
      return;
    }
    const request = new AbortController();
    const unsubscribe = connection.subscribeConnection(() => {
      if (!currentRuntime()) request.abort();
    });
    void go(request.signal).finally(unsubscribe);
  };
  const selectSession = (id: string) =>
    whileConnected(async (signal) => {
      try {
        if ((await agent.openExistingAgentSession(id, signal)) === "missing") {
          warn(t("workbenchSearch.sessionUnavailable"));
        }
      } catch (error) {
        if (!signal.aborted) warn(t("workbenchSearch.sessionUnavailable"), failureMessage(error));
      }
    });
  const currentFolder = async () => {
    if (!workspaceId || !currentRuntime()) return false;
    return (await agent.isActiveFolder(activeSessionId, workspaceId)) && currentRuntime();
  };
  const openFile = async (path: string, origin?: HTMLElement) => {
    try {
      if (await currentFolder()) {
        openWorkspaceFile(workspace, path, undefined, origin);
      } else {
        warn(t("workbenchSearch.scopeChanged"));
      }
    } catch (error) {
      warn(t("workbenchSearch.scopeChanged"), failureMessage(error));
    }
  };

  const sessionItems = catalog
    ? catalog.matches(term, showRecents ? RECENT_SESSIONS : undefined).map((session) => {
        const project = session.project ?? (session.projectId ? t("projects.unknown") : undefined);
        return {
          id: `session:${session.id}`,
          onSelect: () => selectSession(session.id),
          children: (
            <RecordSummary
              title={session.title}
              time={
                <RecordTime
                  at={session.time}
                  locale={locale}
                  variant={session.repeatedTitle ? "moment" : "relative"}
                />
              }
              description={
                (session.workspace || project) && (
                  <span
                    title={session.path || undefined}
                    {...stylex.props(styles.place, vocab.truncate)}
                  >
                    {project && <bdi>{project}</bdi>}
                    {project && session.workspace && " · "}
                    {session.workspace && <bdi>{session.workspace}</bdi>}
                  </span>
                )
              }
            />
          ),
        };
      })
    : [];
  const matchingFiles = files.entries
    ?.filter(({ kind }) => kind !== "directory")
    .slice(0, FILE_ROWS);
  const fileItems = (matchingFiles ?? []).map(({ path }) => ({
    id: `file:${path}`,
    onSelect: (origin?: HTMLElement) => void openFile(path, origin),
    children: <FileResult path={path} />,
  }));
  const titles = new Map(sessions.data?.map(({ id, title }) => [id, title]));
  const messageItems = (found.messages ?? []).flatMap((message) => {
    const { sessionId, itemId, sentAt, excerpt } = message;
    const title = titles.get(sessionId);
    if (title === undefined) return [];
    const [first] = message.found;
    return [
      {
        id: `message:${itemId}`,
        onSelect: (origin?: HTMLElement) =>
          whileConnected((signal) =>
            openSource({ kind: "message", sessionId, itemId }, origin, {
              quote: first && excerpt.slice(first.start, first.end),
              signal,
            }),
          ),
        children: (
          <RecordSummary
            title={sessionDisplayTitle(t, title)}
            time={<RecordTime at={sentAt} locale={locale} variant="relative" />}
            description={<RecordExcerpt found={message.found}>{excerpt}</RecordExcerpt>}
          />
        ),
      },
    ];
  });
  const outcomes = !available
    ? t("runtime.connection.unavailable")
    : sessions.isError
      ? t("workbenchSearch.sessionsFailed")
      : files.error
        ? t("workbenchSearch.filesFailed")
        : found.error
          ? t("workbenchSearch.messagesFailed")
          : undefined;

  return {
    descriptionId,
    pending,
    unavailable: !available || !!outcomes,
    sessions: {
      id: "sessions",
      label: t(term ? "workbenchSearch.sessions" : "workbenchSearch.recent"),
      items: sessionItems,
    },
    files: { id: "files", label: t("workbenchSearch.files"), items: fileItems },
    messages: { id: "messages", label: t("workbenchSearch.messages"), items: messageItems },
    notice: (
      <div {...stylex.props(styles.notice, type.uiXs)}>
        {!workspaceId && term && <div id={descriptionId}>{t("workbenchSearch.noWorkspace")}</div>}
        <div role="status">
          {outcomes ??
            (pending
              ? t("common.loading")
              : found.incomplete
                ? t("workbenchSearch.messagesIncomplete")
                : null)}
        </div>
      </div>
    ),
  };
}
