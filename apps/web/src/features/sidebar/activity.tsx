import { DataView } from "@/ui/index";
import { useAgentSessions } from "@/features/agent/public/session";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { PendingInputSection } from "@/features/sidebar/ui/PendingInputSection";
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
    <CollectionSection title={t("workIndex.section.pinned")} collapsible defaultOpen>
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
    <CollectionSection title={t("workIndex.section.recent")}>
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

export const sidebarActivity = definePlugin({
  name: "flame.builtin.sidebar-activity",
  setup(ctx) {
    contributeWorkIndexItem(ctx.contributions, {
      id: "pending-input",
      order: -20,
      component: PendingInputSection,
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
  },
});
