import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { AnimatePresence } from "motion/react";
import { dayKey, formatClock, formatDay, vocab } from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { AgentRow } from "@/ui/agent/index";
import { SessionRow } from "@/features/sidebar/ui/SessionRow";
import { useSidebar } from "./SidebarProvider";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { type WorkIndexActions } from "@/features/navigation/public/workIndex";
import { type WorkSession } from "@/features/navigation/public/workIndex";

const VISIBLE_CAP = 5;

function distinctFolderLabels(sessions: readonly WorkSession[]): string[] | undefined {
  const paths = sessions.map((session) => session.workspace.path);
  const labels = workspaceLabels(paths);
  if (paths.length < 2 || labels.size !== paths.length || paths.some((path) => !path)) {
    return undefined;
  }
  const parts = paths.map((path) => (labels.get(path) ?? path).split("/"));
  // Leave out shared directory names when the title already ties these rows together.
  while (parts.every((path) => path.length > 1 && path.at(-1) === parts[0]?.at(-1))) {
    for (const path of parts) path.pop();
  }
  return parts.map((path) => path.join("/"));
}

function activityLabel(session: WorkSession, locale: string): string {
  return dayKey(session.time) === dayKey(Date.now())
    ? formatClock(locale, session.time)
    : formatDay(locale, session.time);
}

function repeatedTitleQualifiers(
  sessions: readonly WorkSession[],
  t: Translate,
  locale: string,
): ReadonlyMap<string, string> {
  const byTitle = new Map<string, WorkSession[]>();
  for (const session of sessions) {
    const title = sessionDisplayTitle(t, session.title);
    const matches = byTitle.get(title);
    if (matches) matches.push(session);
    else byTitle.set(title, [session]);
  }

  const qualifiers = new Map<string, string>();
  for (const matches of byTitle.values()) {
    if (matches.length < 2) continue;
    const projects = matches.map((session) => session.projectName ?? "");
    const distinctProjects =
      projects.every(Boolean) && new Set(projects).size === matches.length ? projects : undefined;
    const folders = distinctProjects ? undefined : distinctFolderLabels(matches);
    const labels =
      distinctProjects ?? folders ?? matches.map((session) => activityLabel(session, locale));
    matches.forEach((session, index) => {
      const label = labels[index];
      if (label) qualifiers.set(session.id, label);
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
  const [showAll, setShowAll] = useState(false);
  const pinnedVisible = useSidebar().expanded.has("pinned");
  const recent = sessions.slice(0, VISIBLE_CAP);
  const older = sessions.slice(VISIBLE_CAP);
  const activeOlder = older.filter((session) => session.id === activeSessionId);
  const extraCount = older.length - activeOlder.length;
  const visibleOlder = showAll ? older : activeOlder;
  const visible = [...recent, ...visibleOlder];
  const order = visible.map((session) => session.id).join();
  const qualifiers = repeatedTitleQualifiers(sessions, t, locale);
  const renderRow = (session: WorkSession) => (
    <SessionRow
      key={session.id}
      session={session}
      qualifier={qualifiers.get(session.id)}
      active={
        session.id === activeSessionId &&
        !(indented && session.preferences.favorite && pinnedVisible)
      }
      indented={indented}
      order={order}
      onSelect={actions.selectSession}
    />
  );

  const disclosure = extraCount > 0 && (
    <AgentRow
      tone="faint"
      indent={indented ? "nested" : "none"}
      aria-expanded={showAll}
      onClick={() => setShowAll((open) => !open)}
    >
      {t(showAll ? "workIndex.showLess" : "workIndex.showMore")}
    </AgentRow>
  );
  return (
    <div {...stylex.props(vocab.column)}>
      {/* One keyed list keeps a row and its open menu mounted when activity moves it past the cap. */}
      <AnimatePresence initial={false}>{visible.map(renderRow)}</AnimatePresence>
      {disclosure}
    </div>
  );
}
