import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import { Icon, TextButton } from "@/ui/index";
import { vocab } from "@flame/ui";
import { SessionRow } from "@/features/sidebar/ui/SessionRow";
import { useT } from "@/lib/i18n/index";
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
  moreNested: { paddingLeft: "var(--nested-row-indent)" },
});

const VISIBLE_CAP = 5;

export function SessionList({
  sessions,
  actions,
  activeSessionId,
  indented = false,
  showTime = true,
}: {
  sessions: readonly WorkSession[];
  actions: WorkIndexActions;
  activeSessionId: string;
  indented?: boolean;
  showTime?: boolean;
}) {
  const t = useT();
  const olderId = useId();
  const [showAll, setShowAll] = useState(false);
  const recent = sessions.slice(0, VISIBLE_CAP);
  const older = sessions.slice(VISIBLE_CAP);
  const activeOlder = older.filter((session) => session.id === activeSessionId);
  const extraCount = older.length - activeOlder.length;
  const visibleOlder = showAll ? older : activeOlder;
  const renderRow = (session: WorkSession) => (
    <SessionRow
      key={session.id}
      session={session}
      active={session.id === activeSessionId}
      indented={indented}
      showTime={showTime}
      onSelect={actions.selectSession}
      onFork={actions.forkSession}
      onDelete={actions.deleteSession}
      onToggleFavorite={actions.toggleFavorite}
    />
  );

  return (
    <div {...stylex.props(vocab.column)}>
      {recent.map(renderRow)}
      {extraCount > 0 && (
        <TextButton
          type="button"
          aria-controls={olderId}
          aria-expanded={showAll}
          onClick={() => setShowAll((open) => !open)}
          shape="row"
          size="xs"
          className={stylex.props(sl.more, indented && sl.moreNested).className}
        >
          {showAll ? t("workIndex.showLess") : t("workIndex.showMore", { count: extraCount })}
          <Icon name={showAll ? "chevron-up" : "chevron-down"} size="xs" />
        </TextButton>
      )}
      <div id={olderId} hidden={visibleOlder.length === 0}>
        {visibleOlder.map(renderRow)}
      </div>
    </div>
  );
}
