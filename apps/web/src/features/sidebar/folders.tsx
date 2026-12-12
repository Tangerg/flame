import * as stylex from "@stylexjs/stylex";
import { DataView } from "@/ui/index";
import { vocab } from "@flame/ui";
import { AgentWorkIndexGroupList } from "@/ui/agent/index";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { FolderRow } from "@/features/sidebar/ui/FolderRow";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { useSessionGroupDisclosure } from "@/features/sidebar/ui/useSessionGroupDisclosure";
import { useT } from "@/lib/i18n/index";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { type WorkGroup, type WorkFolder } from "@/features/navigation/public/workIndex";
import { type WorkIndexActions } from "@/features/navigation/public/workIndex";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useWorkIndex } from "@/features/navigation/public/workIndex";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { workGroupHasRunning, workGroupPendingCount } from "@/features/navigation/public/workIndex";
import { definePlugin } from "@/extensions/definePlugin";
import { space } from "@flame/ui/tokens.stylex";

function FolderGroupNode({
  group,
  actions,
  activeCwd,
  activeSessionId,
  onNewSession,
}: {
  group: WorkGroup;
  actions: WorkIndexActions;
  activeCwd: string | undefined;
  activeSessionId: string;
  onNewSession: (folder: WorkFolder) => void;
}) {
  const [open, setOpen] = useSessionGroupDisclosure(group.sessions, activeSessionId, true);
  const pending = workGroupPendingCount(group);
  const running = workGroupHasRunning(group);

  return (
    <div {...stylex.props(vocab.column)}>
      <FolderRow
        folder={group.folder}
        active={group.folder.id === activeCwd && !open}
        open={open}
        count={group.sessions.length}
        pending={pending}
        running={running}
        onToggle={() => setOpen((v) => !v)}
        onNewSession={onNewSession}
        canCreateSession={actions.canCreateSession}
      />
      {open && group.sessions.length > 0 && (
        <SessionList
          sessions={group.sessions}
          actions={actions}
          activeSessionId={activeSessionId}
          indented
        />
      )}
    </div>
  );
}

function FoldersSection() {
  const t = useT();
  const workIndex = useWorkIndex();
  const actions = useWorkIndexActions();
  const showRead = useRuntimeCommandsAvailable() || workIndex.groups !== undefined;
  const empty = workIndex.groups?.length === 0;

  return (
    <CollectionSection
      title={t("workIndex.section.folders")}
      icon="folder"
      action={{
        label: t("workIndex.action.addFolder"),
        showLabel: empty,
        disabled: !actions.canCreateSession,
        run: actions.chooseSessionFolder,
      }}
      collapsible
    >
      {showRead && !empty && (
        <DataView
          items={workIndex.groups}
          isLoading={workIndex.isLoading}
          failure={workIndex.error}
          onRetry={workIndex.retry}
          skeletonCount={3}
          skeletonVariant="compact"
          loadingLabel={t("common.loading")}
          error={{
            title: t("folders.error.title"),
            sub: t("folders.error.sub"),
            size: "compact",
            align: "start",
            style: { paddingInline: space.s2, paddingBlock: space.s1_5 },
          }}
        >
          {(items) => (
            <AgentWorkIndexGroupList>
              {items.map((group) => (
                <FolderGroupNode
                  key={group.folder.id}
                  group={group}
                  actions={actions}
                  activeCwd={workIndex.activeCwd}
                  activeSessionId={workIndex.activeSessionId}
                  onNewSession={(folder) => actions.startSessionInFolder(folder.id)}
                />
              ))}
            </AgentWorkIndexGroupList>
          )}
        </DataView>
      )}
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
