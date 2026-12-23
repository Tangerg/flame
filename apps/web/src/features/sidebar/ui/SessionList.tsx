import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { Icon, TextButton } from "@/ui/index";
import { formatClock, formatDay, vocab } from "@flame/ui";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { SessionRow } from "@/features/sidebar/ui/SessionRow";
import { useSidebar } from "./SidebarProvider";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { type WorkIndexActions } from "@/features/navigation/public/workIndex";
import { type WorkSession } from "@/features/navigation/public/workIndex";
import { space } from "@flame/ui/tokens.stylex";
const sl = stylex.create({
  more: {
    justifyContent: "space-between",
    marginBlock: space.s0_5,
    paddingInline: space.s2,
    paddingBlock: space.s1,
    textAlign: "start",
  },
  moreNested: { paddingInlineStart: "var(--nested-row-indent)" },
});

const VISIBLE_CAP = 5;

function distinctFolderLabels(sessions: readonly WorkSession[]): string[] | undefined {
  const paths = sessions.map((session) => session.workspacePath);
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

function activityLabels(sessions: readonly WorkSession[], locale: string): string[] {
  const days = sessions.map((session) => formatDay(locale, session.time));
  const distinct = (labels: string[]) => new Set(labels).size === sessions.length;
  if (distinct(days)) return days;

  const clocks = (precision: "minute" | "second" | "millisecond") =>
    sessions.map((session) => formatClock(locale, session.time, precision));
  for (const precision of ["minute", "second"] as const) {
    const labels = clocks(precision);
    if (distinct(labels)) return labels;
  }
  const precise = clocks("millisecond");
  if (distinct(precise) || new Set(days).size === 1) return precise;
  return precise.map((time, index) => `${days[index]} ${time}`.trim());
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
    const labels = distinctProjects ?? folders ?? activityLabels(matches, locale);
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
  const qualifiers = repeatedTitleQualifiers(sessions, t, locale);
  const renderRow = (session: WorkSession) => (
    <SessionRow
      key={session.id}
      session={session}
      qualifier={qualifiers.get(session.id)}
      active={session.id === activeSessionId && !(indented && session.favorite && pinnedVisible)}
      indented={indented}
      onSelect={actions.selectSession}
    />
  );

  const disclosure = extraCount > 0 && (
    <TextButton
      key="show-more"
      type="button"
      aria-expanded={showAll}
      onClick={() => setShowAll((open) => !open)}
      shape="row"
      size="xs"
      className={stylex.props(sl.more, indented && sl.moreNested).className}
    >
      {showAll ? t("workIndex.showLess") : t("workIndex.showMore", { count: extraCount })}
      <Icon name={showAll ? "chevron-up" : "chevron-down"} size="xs" />
    </TextButton>
  );
  // Keep the row and its menu mounted when live activity moves it past Show more.
  const rows = [...recent.map(renderRow), disclosure, ...visibleOlder.map(renderRow)];
  return <div {...stylex.props(vocab.column)}>{rows}</div>;
}
