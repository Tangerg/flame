import * as stylex from "@stylexjs/stylex";
import { createRef, type Ref, useId } from "react";
import { create } from "zustand";
import { SkeletonList } from "@/ui/index";
import { DialogPresence, Disclosure, vocab } from "@flame/ui";
import { AgentRow, AgentWorkIndexGroupList, useAgentShellElement } from "@/ui/agent/index";
import { useSidebarDrawer } from "@/features/workspace/public/sidebarDrawer";
import { CollectionSection } from "@/features/sidebar/ui/CollectionSection";
import { FailureRow } from "@/features/sidebar/ui/FailureRow";
import { ProjectRow } from "@/features/sidebar/ui/ProjectRow";
import { SessionList } from "@/features/sidebar/ui/SessionList";
import { useT } from "@/lib/i18n/index";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { type WorkProjectGroup } from "@/features/navigation/public/workIndex";
import { type WorkIndexActions } from "@/features/navigation/public/workIndex";
import { contributeWorkIndexItem } from "@/features/navigation/public/workIndex";
import { useSidebar } from "@/features/sidebar/ui/SidebarProvider";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { groupSignal } from "@/features/navigation/public/workIndex";
import {
  ProjectNameDialog,
  useProjects,
  useProjectsAccess,
} from "@/features/projects/public/projects";
import { definePlugin } from "@/extensions/definePlugin";
import { contributeLayout } from "@/extensions/contributeHelpers";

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
    <Disclosure open={open} {...stylex.props(vocab.column)}>
      <ProjectRow
        project={group.project}
        active={shown}
        open={open}
        hasSessions={group.sessions.length > 0}
        sessionsId={sessionsId}
        signal={open ? undefined : groupSignal(group)}
        onOpen={() => access.openHome(group.project.id)}
        onToggle={() => toggle(key)}
        onNewSession={() => actions.startSession(group.project.id)}
      />
      <Disclosure.Content id={sessionsId} inert={!open}>
        {group.sessions.length > 0 && (
          <SessionList
            sessions={group.sessions}
            actions={actions}
            activeSessionId={activeSessionId}
            indented
          />
        )}
      </Disclosure.Content>
    </Disclosure>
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
  const available = useRuntimeCommandsAvailable();
  const showRead = available || groups !== undefined;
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
        disabled: !available,
        run: onCreate,
      }}
    >
      {hasProjects &&
        (active ? (
          render(active)
        ) : projects.isPending ? (
          <SkeletonList count={2} variant="compact" label={t("common.loading")} />
        ) : (
          <FailureRow
            failure={projects.error}
            title={t("projects.error.title")}
            onRetry={() => void projects.refetch()}
          />
        ))}
      {archived.length > 0 && (
        <AgentRow tone="faint" aria-expanded={showArchived} onClick={() => toggle("archived")}>
          {t("projects.archived", { count: archived.length })}
        </AgentRow>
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
        return (
          <DialogPresence>
            {creating && (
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
            )}
          </DialogPresence>
        );
      },
    });
  },
});
