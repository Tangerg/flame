import * as stylex from "@stylexjs/stylex";
import { SkeletonList } from "@/ui/index";
import { Disclosure, vocab } from "@flame/ui";
import { AgentWorkIndexGroupList } from "@/ui/agent/index";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { FailureRow } from "@/features/sidebar/ui/FailureRow";
import { FolderRow } from "@/features/sidebar/ui/FolderRow";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { useT } from "@/lib/i18n/index";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { type WorkGroup } from "@/features/navigation/public/workIndex";
import { type WorkIndexActions } from "@/features/navigation/public/workIndex";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useSidebar } from "@/features/sidebar/ui/SidebarProvider";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { groupSignal } from "@/features/navigation/public/workIndex";
import { definePlugin } from "@/extensions/definePlugin";

function FolderGroupNode({
  group,
  actions,
  activeWorkspaceId,
  activeSessionId,
}: {
  group: WorkGroup;
  actions: WorkIndexActions;
  activeWorkspaceId: string | undefined;
  activeSessionId: string;
}) {
  const { expanded, toggle } = useSidebar();
  const { id, path = "" } = group.folder;
  const key = `folder:${id}` as const;
  const open = expanded.has(key);

  return (
    <Disclosure open={open} {...stylex.props(vocab.column)}>
      <FolderRow
        folder={group.folder}
        active={id === activeWorkspaceId && !open}
        open={open}
        signal={open ? undefined : groupSignal(group)}
        onToggle={() => toggle(key)}
        onNewSession={() => actions.startSessionInFolder({ workspaceId: id, path })}
      />
      {group.sessions.length > 0 && (
        <Disclosure.Content inert={!open}>
          <SessionList
            sessions={group.sessions}
            actions={actions}
            activeSessionId={activeSessionId}
            indented
          />
        </Disclosure.Content>
      )}
    </Disclosure>
  );
}

function FoldersSection() {
  const t = useT();
  const workIndex = useSidebar().index;
  const actions = useWorkIndexActions();
  const available = useRuntimeCommandsAvailable();
  const showRead = available || workIndex.groups !== undefined;
  const empty = workIndex.groups?.length === 0;

  return (
    <CollectionSection
      section="folders"
      action={{
        label: t("workIndex.action.addFolder"),
        disabled: !available,
        run: actions.addFolder,
      }}
    >
      {showRead &&
        !empty &&
        (workIndex.groups ? (
          <AgentWorkIndexGroupList>
            {workIndex.groups.map((group) => (
              <FolderGroupNode
                key={group.folder.id}
                group={group}
                actions={actions}
                activeWorkspaceId={workIndex.activeWorkspaceId}
                activeSessionId={workIndex.activeSessionId}
              />
            ))}
          </AgentWorkIndexGroupList>
        ) : workIndex.isLoading ? (
          <SkeletonList count={3} variant="compact" label={t("common.loading")} />
        ) : (
          <FailureRow
            failure={workIndex.error}
            title={t("folders.error.title")}
            onRetry={workIndex.retry}
          />
        ))}
    </CollectionSection>
  );
}

export const sidebarFolders = definePlugin({
  name: "flame.builtin.sidebar-folders",
  setup(ctx) {
    contributeWorkIndexItem(ctx.contributions, {
      id: "folders",
      order: 0,
      component: FoldersSection,
    });
  },
});
