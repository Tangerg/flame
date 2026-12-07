import * as stylex from "@stylexjs/stylex";
import { DataView, SectionLabel } from "@/ui/index";
import { useAgentSessions } from "@/features/agent/public/session";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { useT } from "@/lib/i18n/index";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useWorkIndex } from "@/features/navigation/public/workIndex";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { definePlugin } from "@/extensions/definePlugin";
import { space } from "@flame/ui/tokens.stylex";
const rc = stylex.create({
  label: { paddingInline: space.s2, paddingTop: 0, paddingBottom: space.s2 },
});

function UngroupedSection() {
  const t = useT();
  const workIndex = useWorkIndex();
  const actions = useWorkIndexActions();

  if (workIndex.ungrouped.length === 0) return null;

  return (
    <>
      <SectionLabel className={stylex.props(rc.label).className}>
        {t("workIndex.section.ungrouped")}
      </SectionLabel>
      <SessionList
        sessions={workIndex.ungrouped}
        actions={actions}
        activeSessionId={workIndex.activeSessionId}
      />
    </>
  );
}

export function SessionActivity({ pinned }: { pinned: boolean }) {
  const t = useT();
  const catalog = useAgentSessions();
  const { activeSessionId, recents } = useWorkIndex();
  const actions = useWorkIndexActions();
  const sessions = pinned ? recents.filter((session) => session.favorite) : recents;
  return (
    <DataView
      items={sessions}
      isLoading={catalog.isPending}
      failure={catalog.data === undefined ? catalog.error : undefined}
      onRetry={() => void catalog.refetch()}
      skeletonVariant="compact"
      empty={{
        title: t(pinned ? "workIndex.empty.pinned" : "projects.home.noSessions"),
        size: "compact",
      }}
    >
      {(items) => (
        <SessionList sessions={items} activeSessionId={activeSessionId} actions={actions} />
      )}
    </DataView>
  );
}

export const sidebarUngrouped = definePlugin({
  name: "flame.builtin.sidebar-ungrouped",
  setup(ctx) {
    contributeWorkIndexItem(ctx.contributions, {
      id: "ungrouped",
      order: 10,
      component: UngroupedSection,
    });
  },
});
