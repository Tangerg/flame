import { Briefcase, Folder, GitBranch, Server, X } from "@flame/icons/react";
import { ChoiceMenu, ContextBar, FolderName, NoticeTray } from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeLocationLabel } from "@/features/connection/public/runtimeLocation";
import { useProjects } from "@/features/projects/public/projects";
import { useT } from "@/lib/i18n/index";
import { FolderPicker } from "./FolderPicker";
import { useSessionEnvironment } from "./SessionEnvironment";
import { useFolderName, useStartingPlace, type StartingPlace } from "./startingPlace";

export function ComposerEnvironment({ shown }: { shown: boolean }) {
  const place = useStartingPlace();
  return (
    <NoticeTray.Row shown={shown && !!place}>
      {place && <EnvironmentRow place={place} />}
    </NoticeTray.Row>
  );
}

function EnvironmentRow({ place }: { place: StartingPlace }) {
  const t = useT();
  const runtime = useRuntime();
  const { folder, projectId, fixed } = place;
  const name = useFolderName(folder?.workspaceId, folder?.path, folder?.kind);
  const { elsewhere, branch } = useSessionEnvironment(folder?.workspaceId);
  return (
    <ContextBar label={t("session.environment.label")} inset>
      {!fixed ? (
        <FolderPicker place={place} placement="top start">
          {(props) => (
            <ContextBar.Trigger
              {...props}
              icon={Folder}
              aria-label={
                name ? t("composer.folder.change", { folder: name }) : t("composer.folder.choose")
              }
              prompt={!name}
            >
              {name ? <FolderName suffix={name} /> : t("composer.folder.choose")}
            </ContextBar.Trigger>
          )}
        </FolderPicker>
      ) : (
        name && (
          <ContextBar.Item
            icon={Folder}
            label={t("session.environment.directory")}
            value={name}
            fullValue={folder?.path}
          />
        )
      )}
      {projectId && <ProjectChoice place={place} projectId={projectId} />}
      {branch && (
        <ContextBar.Item
          icon={GitBranch}
          label={branch.label}
          fullValue={branch.value}
          value={branch.detached ? `${branch.detached} ${branch.name}` : branch.name}
        />
      )}
      {elsewhere && (
        <ContextBar.Item
          icon={Server}
          label={t("connection.location.label")}
          value={runtimeLocationLabel(runtime, elsewhere, t)}
        />
      )}
    </ContextBar>
  );
}

function ProjectChoice({ place, projectId }: { place: StartingPlace; projectId: string }) {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const projects = useProjects();
  const project = projects.data?.find(({ id }) => id === projectId);
  const name = project?.name ?? t(projects.isPending ? "common.loading" : "projects.unknown");
  if (place.fixed) {
    return <ContextBar.Item icon={Briefcase} label={t("projects.home.title")} value={name} />;
  }
  const moveTo = (next?: string) =>
    agent.startDraft({ place: { folder: place.folder, projectId: next } });
  return (
    <ChoiceMenu
      label={t("projects.home.title")}
      icon={Briefcase}
      placement="top start"
      trigger={
        <ContextBar.Trigger
          icon={Briefcase}
          aria-label={t("composer.project.change", { project: name })}
        >
          {name}
        </ContextBar.Trigger>
      }
      loadingLabel={projects.data ? undefined : t("common.loading")}
      options={
        projects.data
          ?.filter(({ id, archived }) => !archived || id === projectId)
          .map(({ id, name }) => ({
            value: id,
            label: name,
          })) ?? []
      }
      value={projectId}
      onValueChange={moveTo}
      onAfterClose={() => composer.focus()}
      action={{ icon: X, label: t("composer.project.none"), onChoose: () => moveTo() }}
    />
  );
}
