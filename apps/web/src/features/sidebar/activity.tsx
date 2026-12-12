import { DataView } from "@/ui/index";
import { useAgentSessions } from "@/features/agent/public/session";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { AttentionSection } from "@/features/sidebar/ui/AttentionSection";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { useT } from "@/lib/i18n/index";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useWorkIndex } from "@/features/navigation/public/workIndex";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { definePlugin } from "@/extensions/definePlugin";

function PinnedSection() {
  const t = useT();
  const { activeSessionId, recents } = useWorkIndex();
  const actions = useWorkIndexActions();
  const pinned = recents.filter((session) => session.favorite);

  if (pinned.length === 0) return null;

  return (
    <CollectionSection icon="pin" title={t("workIndex.section.pinned")} collapsible defaultOpen>
      <SessionList
        sessions={pinned}
        actions={actions}
        activeSessionId={activeSessionId}
      />
    </CollectionSection>
  );
}

function RecentSection() {
  const t = useT();
  const catalog = useAgentSessions();
  const { activeSessionId, recents } = useWorkIndex();
  const actions = useWorkIndexActions();
  const sessions = recents.filter((session) => !session.favorite);

  if (catalog.data !== undefined && sessions.length === 0) return null;

  return (
    <CollectionSection icon="clock" title={t("workIndex.section.recent")}>
      <DataView
        items={sessions}
        isLoading={catalog.isPending}
        failure={catalog.data === undefined ? catalog.error : undefined}
        onRetry={() => void catalog.refetch()}
        skeletonVariant="compact"
      >
        {(items) => (
          <SessionList sessions={items} activeSessionId={activeSessionId} actions={actions} />
        )}
      </DataView>
    </CollectionSection>
  );
}

function HiddenSection() {
  const t = useT();
  const { activeSessionId, hidden } = useWorkIndex();
  const actions = useWorkIndexActions();
  if (hidden.length === 0) return null;

  return (
    <CollectionSection icon="eye-off" title={t("workIndex.section.hidden")} collapsible>
      <SessionList sessions={hidden} actions={actions} activeSessionId={activeSessionId} />
    </CollectionSection>
  );
}

export const sidebarActivity = definePlugin({
  name: "flame.builtin.sidebar-activity",
  setup(ctx) {
    contributeWorkIndexItem(ctx.contributions, {
      id: "attention",
      order: -20,
      component: AttentionSection,
    });
    contributeWorkIndexItem(ctx.contributions, {
      id: "pinned",
      order: -10,
      component: PinnedSection,
    });
    contributeWorkIndexItem(ctx.contributions, {
      id: "recent",
      order: 10,
      component: RecentSection,
    });
    contributeWorkIndexItem(ctx.contributions, {
      id: "hidden",
      order: 20,
      component: HiddenSection,
    });
  },
});
