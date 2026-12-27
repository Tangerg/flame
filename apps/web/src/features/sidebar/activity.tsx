import { SkeletonList } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useAgentSessions } from "@/features/agent/public/session";
import { useRuntimePresence } from "@/features/connection/public/serviceStatus";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { AttentionSection } from "@/features/sidebar/ui/AttentionSection";
import { FailureRow } from "@/features/sidebar/ui/FailureRow";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useSidebar } from "@/features/sidebar/ui/SidebarProvider";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { definePlugin } from "@/extensions/definePlugin";

function PinnedSection() {
  const { activeSessionId, recents } = useSidebar().index;
  const actions = useWorkIndexActions();
  const pinned = recents.filter((session) => session.preferences.favorite);

  if (pinned.length === 0) return null;

  return (
    <CollectionSection section="pinned">
      <SessionList sessions={pinned} actions={actions} activeSessionId={activeSessionId} />
    </CollectionSection>
  );
}

function RecentSection() {
  const t = useT();
  const catalog = useAgentSessions();
  const runtime = useRuntimePresence();
  const { activeSessionId, recents } = useSidebar().index;
  const actions = useWorkIndexActions();
  const sessions = recents.filter((session) => !session.preferences.favorite);

  if (catalog.data !== undefined && sessions.length === 0) return null;
  if (runtime === "missing") return null;

  return (
    <CollectionSection section="recent">
      {catalog.isPending ? (
        <SkeletonList variant="label" label={t("common.loading")} />
      ) : catalog.data === undefined ? (
        <FailureRow
          failure={catalog.error}
          title={t("sessions.error.title")}
          onRetry={() => void catalog.refetch()}
        />
      ) : (
        <SessionList sessions={sessions} activeSessionId={activeSessionId} actions={actions} />
      )}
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
