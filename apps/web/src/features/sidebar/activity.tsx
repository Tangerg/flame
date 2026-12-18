import { DataView } from "@/ui/index";
import { useAgentSessions } from "@/features/agent/public/session";
import { useRuntimeServiceStatus } from "@/features/connection/public/serviceStatus";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { AttentionSection } from "@/features/sidebar/ui/AttentionSection";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useSidebar } from "@/features/sidebar/ui/SidebarProvider";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { definePlugin } from "@/extensions/definePlugin";

function PinnedSection() {
  const { activeSessionId, recents } = useSidebar().index;
  const actions = useWorkIndexActions();
  const pinned = recents.filter((session) => session.favorite);

  if (pinned.length === 0) return null;

  return (
    <CollectionSection section="pinned">
      <SessionList
        sessions={pinned}
        actions={actions}
        activeSessionId={activeSessionId}
      />
    </CollectionSection>
  );
}

function RecentSection() {
  const catalog = useAgentSessions();
  const { phase } = useRuntimeServiceStatus();
  const { activeSessionId, recents } = useSidebar().index;
  const actions = useWorkIndexActions();
  const sessions = recents.filter((session) => !session.favorite);

  if (catalog.data !== undefined && sessions.length === 0) return null;
  // The connection notice explains an outage, and reconnecting reloads the catalog.
  if (catalog.isError && (phase === "unavailable" || phase === "reconnecting")) return null;

  return (
    <CollectionSection section="recent">
      <DataView
        items={sessions}
        isLoading={catalog.isPending}
        failure={catalog.data === undefined ? catalog.error : undefined}
        onRetry={() => void catalog.refetch()}
        skeletonVariant="compact"
        error={{ size: "compact" }}
      >
        {(items) => (
          <SessionList sessions={items} activeSessionId={activeSessionId} actions={actions} />
        )}
      </DataView>
    </CollectionSection>
  );
}

function HiddenSection() {
  const { activeSessionId, hidden } = useSidebar().index;
  const actions = useWorkIndexActions();
  if (hidden.length === 0) return null;

  return (
    <CollectionSection section="hidden">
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
