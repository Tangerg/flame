import * as stylex from "@stylexjs/stylex";
import { createRef, type Ref, useId } from "react";
import { create } from "zustand";
import { DataView } from "@/ui/index";
import { TextButton } from "@/ui/index";
import { vocab } from "@flame/ui";
import { AgentWorkIndexGroupList, useAgentShellElement } from "@/ui/agent/index";
import { useSidebarDrawer } from "@/features/workspace/public/sidebarDrawer";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { ProjectRow } from "@/features/sidebar/ui/ProjectRow";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { useT } from "@/lib/i18n/index";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { type WorkProjectGroup } from "@/features/navigation/public/workIndex";
import { type WorkIndexActions } from "@/features/navigation/public/workIndex";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useSidebar } from "@/features/sidebar/ui/SidebarProvider";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { workGroupHasRunning, workGroupPendingCount } from "@/features/navigation/public/workIndex";
import {
  ProjectNameDialog,
  useProjects,
  useProjectsAccess,
} from "@/features/projects/public/projects";
import { definePlugin } from "@/extensions/definePlugin";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { space } from "@flame/ui/tokens.stylex";
const pj = stylex.create({
  archived: { paddingInline: space.s2, paddingBlock: space.s1 },
});

function ProjectGroupNode({
  group,
  actions,
  shown,
  activeSessionId,
}: {
  group: WorkProjectGroup;
  actions: WorkIndexActions;
  shown: boolean;
  activeSessionId: string;
}) {
  const access = useProjectsAccess();
  const { expanded, toggle } = useSidebar();
  const key = `project:${group.project.id}` as const;
  const open = expanded.has(key);
  const sessionsId = useId();
  return (
    <div {...stylex.props(vocab.column)}>
      <ProjectRow
        project={group.project}
        shown={shown}
        containsActiveSession={group.sessions.some((session) => session.id === activeSessionId)}
        open={open}
        count={group.sessions.length}
        sessionsId={sessionsId}
        pending={workGroupPendingCount(group)}
        running={workGroupHasRunning(group)}
        onOpen={() => access.openHome(group.project.id)}
        onToggle={() => toggle(key)}
        onNewSession={() => actions.createSession(group.project.id)}
        canCreateSession={actions.canCreateSession}
      />
      <div id={sessionsId} hidden={!open}>
        {open && group.sessions.length > 0 && (
          <SessionList
            sessions={group.sessions}
            actions={actions}
            activeSessionId={activeSessionId}
            indented
          />
        )}
      </div>
    </div>
  );
}

function ProjectsSection({ onCreate, ref }: { onCreate(): void; ref: Ref<HTMLButtonElement> }) {
  const t = useT();
  const { index: workIndex, expanded, toggle, shownProject } = useSidebar();
  const actions = useWorkIndexActions();
  const projects = useProjects();
  const showArchived = expanded.has("archived");
  const groups = workIndex.projects;
  const active = groups?.filter((group) => !group.project.archived);
  const showRead = useRuntimeCommandsAvailable() || groups !== undefined;
  const archived = groups?.filter((group) => group.project.archived) ?? [];
  const hasProjects = showRead && (active === undefined || active.length > 0);

  const render = (items: readonly WorkProjectGroup[]) => (
    <AgentWorkIndexGroupList>
      {items.map((group) => (
        <ProjectGroupNode
          key={group.project.id}
          group={group}
          actions={actions}
          shown={shownProject === group.project.id}
          activeSessionId={workIndex.activeSessionId}
        />
      ))}
    </AgentWorkIndexGroupList>
  );

  return (
    <CollectionSection
      section="projects"
      action={{
        ref,
        label: t("projects.create.title"),
        disabled: !actions.canCreateSession,
        run: onCreate,
      }}
    >
      {hasProjects && (
        <DataView
          items={active}
          isLoading={projects.isPending && groups === undefined}
          failure={projects.isError && groups === undefined ? projects.error : undefined}
          onRetry={() => void projects.refetch()}
          skeletonCount={2}
          skeletonVariant="compact"
          loadingLabel={t("common.loading")}
          error={{ title: t("projects.error.title"), size: "compact" }}
        >
          {render}
        </DataView>
      )}
      {archived.length > 0 && (
        <TextButton
          type="button"
          shape="row"
          size="xs"
          tone="faint"
          aria-expanded={showArchived}
          onClick={() => toggle("archived")}
          className={stylex.props(pj.archived).className}
        >
          {t("projects.archived", { count: archived.length })}
        </TextButton>
      )}
      {showArchived && archived.length > 0 && render(archived)}
    </CollectionSection>
  );
}

export const sidebarProjects = definePlugin({
  name: "flame.builtin.sidebar-projects",
  setup(ctx) {
    // Switching between docked and compact layouts remounts the sidebar.
    const useCreating = create(() => false);
    const trigger = createRef<HTMLButtonElement>();
    contributeWorkIndexItem(ctx.contributions, {
      id: "projects",
      order: -5,
      component: () => (
        <ProjectsSection ref={trigger} onCreate={() => useCreating.setState(true)} />
      ),
    });
    contributeLayout(ctx.contributions, "app.overlay", {
      id: "projects.create",
      component: function CreateProjectDialog() {
        const creating = useCreating();
        const access = useProjectsAccess();
        const shell = useAgentShellElement();
        const drawer = useSidebarDrawer();
        return creating ? (
          <ProjectNameDialog
            finalFocus={() =>
              drawer.collapsed
                ? (shell?.querySelector<HTMLButtonElement>(
                    ".agent-window-sidebar-control button",
                  ) ?? false)
                : (trigger.current ?? false)
            }
            onClose={() => useCreating.setState(false)}
            onCreated={access.openHome}
          />
        ) : null;
      },
    });
  },
});
