import { NavList, dayKey, formatClock, formatDay, useNow } from "@flame/ui";
import { distinctPathSuffixes } from "@flame/ui/distinct-names";
import { SessionRow } from "./SessionRow";
import { useSidebar } from "./SidebarProvider";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import type { WorkIndexActions, WorkSession } from "@/features/navigation/public/workIndex";

const VISIBLE_CAP = 5;

function distinctFolderLabels(sessions: readonly WorkSession[]): string[] | undefined {
  if (
    sessions.some(
      ({ workspace, worktreeName }) =>
        !workspace.path || (workspace.kind === "task" && !worktreeName),
    )
  ) {
    return undefined;
  }
  const labels = distinctPathSuffixes(
    sessions.flatMap(({ workspace, worktreeName }) => (worktreeName ? [] : [workspace.path])),
  );
  const parts = sessions.map(({ workspace, worktreeName }) =>
    worktreeName ? [worktreeName] : (labels.get(workspace.path) ?? workspace.path).split("/"),
  );
  // Leave out shared directory names when the title already ties these rows together.
  while (parts.every((path) => path.length > 1 && path.at(-1) === parts[0]?.at(-1))) {
    for (const path of parts) {
      path.pop();
    }
  }
  const names = parts.map((path) => path.join("/"));
  return new Set(names).size === names.length ? names : undefined;
}

function activityLabel(session: WorkSession, locale: string, now: number): string {
  return dayKey(session.time) === dayKey(now)
    ? formatClock(locale, session.time)
    : formatDay(locale, session.time, now);
}

function repeatedTitleQualifiers(
  sessions: readonly WorkSession[],
  t: Translate,
  locale: string,
  now: number,
) {
  const byTitle = new Map<string, WorkSession[]>();
  for (const session of sessions) {
    const title = sessionDisplayTitle(t, session.title);
    const matches = byTitle.get(title);
    if (matches) {
      matches.push(session);
    } else {
      byTitle.set(title, [session]);
    }
  }

  const qualifiers = new Map<string, { detail: string } | { note: string }>();
  for (const matches of byTitle.values()) {
    if (matches.length < 2) continue;
    const projects = matches.map((session) => session.projectName ?? "");
    const distinctProjects =
      projects.every(Boolean) && new Set(projects).size === matches.length ? projects : undefined;
    const labels = distinctProjects ?? distinctFolderLabels(matches);
    matches.forEach((session, index) => {
      const detail = labels?.[index];
      qualifiers.set(
        session.id,
        detail ? { detail } : { note: activityLabel(session, locale, now) },
      );
    });
  }
  return qualifiers;
}

export function SessionList({
  sessions,
  actions,
  activeSessionId,
  indented = false,
}: {
  sessions: readonly WorkSession[];
  actions: WorkIndexActions;
  activeSessionId: string;
  indented?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const { groupMark } = useSidebar();
  const qualifiers = repeatedTitleQualifiers(sessions, t, locale, useNow("day"));
  return (
    <NavList
      items={sessions}
      currentId={activeSessionId}
      initial={VISIBLE_CAP}
      moreLabel={t("workIndex.showMore")}
      lessLabel={t("workIndex.showLess")}
      indent={indented ? "nested" : "none"}
    >
      {(session) => (
        <SessionRow
          session={session}
          {...qualifiers.get(session.id)}
          active={session.id === activeSessionId && (indented ? groupMark : true)}
          indented={indented}
          onSelect={actions.selectSession}
        />
      )}
    </NavList>
  );
}
