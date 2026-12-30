import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Button,
  DialogPresence,
  EmptyState,
  HeadingLevel,
  MoreMenu,
  Notice,
  Panel,
  PanelTitle,
  SkeletonText,
  TextEditorDialog,
} from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { DataError, Icon } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useProjectsAccess } from "@/features/projects/application/projectsContext";
import { useProjectHomeTarget } from "@/features/projects/application/projectHome";
import { useProjects, type ProjectSummary } from "@/features/projects/application/projectQueries";
import { ProjectNameDialog } from "./ProjectNameDialog";
import { ProjectOverview } from "./ProjectOverview";
import { soleFileBrowser, useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { space } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  header: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: space.s3 },
  actions: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: space.s1 },
  actionIcon: { display: { default: "block", "@container (max-width: 360px)": "none" } },
});

type ProjectEdit =
  | { kind: "name"; project: ProjectSummary }
  | { kind: "instructions"; project: ProjectSummary; text: string };
type ProjectAction = "archival" | "instructions";

export function ProjectHome() {
  const t = useT();
  const access = useProjectsAccess();
  const projectId = useProjectHomeTarget(access.home);
  const projects = useProjects();
  const project = projects.data?.find((candidate) => candidate.id === projectId);
  if (!project && projects.isError) {
    return (
      <DataError
        failure={projects.error}
        title={t("projects.error.title")}
        onRetry={() => void projects.refetch()}
      />
    );
  }
  if (!project) {
    return projects.isPending || projects.isFetching ? (
      <SkeletonText label={t("common.loading")} />
    ) : (
      <EmptyState icon={iconGlyph("project")} title={t("projects.home.missing")} />
    );
  }
  return <LoadedProjectHome key={project.id} project={project} />;
}

function LoadedProjectHome({ project }: { project: ProjectSummary }) {
  const t = useT();
  const access = useProjectsAccess();
  const actions = useWorkIndexActions();
  const directory = useWorkingDirectory();
  const { navigation } = useWorkspace();
  const { messages } = useNotifications();
  const available = useRuntimeCommandsAvailable();
  const browser = soleFileBrowser(useWorkspaceViews());
  const [edit, setEdit] = useState<ProjectEdit | null>(null);
  const [pending, setPending] = useState<ProjectAction | null>(null);
  const manageTrigger = useRef<HTMLButtonElement>(null);
  const [error, setError] = useState<{ action: ProjectAction; message: string } | null>(null);
  const instructions = edit?.kind === "instructions" ? edit : null;
  const dirty =
    instructions !== null && instructions.text.trim() !== instructions.project.instructions.trim();

  const run = async (action: ProjectAction, change: () => Promise<unknown>) => {
    if (pending !== null) return;
    setPending(action);
    setError(null);
    try {
      await change();
    } catch (cause) {
      setError({ action, message: rpcErrorText(cause) ?? t("projects.error.save") });
    } finally {
      setPending(null);
    }
  };
  const saveInstructions = () => {
    if (!dirty || !instructions) return;
    void run("instructions", async () => {
      await access.commands.update(instructions.project, {
        instructions: instructions.text.trim(),
      });
      setEdit((current) => (current === instructions ? null : current));
    });
  };
  return (
    <HeadingLevel value={1}>
      <Panel
        label={project.name}
        header={
          // The hosted frame already names the view, so the Project's own name is
          // the visible page title.
          <header {...stylex.props(styles.header)}>
            <PanelTitle size="lg">{project.name}</PanelTitle>
            <div {...stylex.props(styles.actions)}>
              <Button variant="primary" size="sm" onClick={() => actions.startSession(project.id)}>
                <Icon name="plus" size="sm" {...stylex.props(styles.actionIcon)} />
                {t("projects.home.newSession")}
              </Button>
              {browser && (
                <Button
                  disabled={!available}
                  aria-haspopup="dialog"
                  onClick={({ currentTarget }) =>
                    directory.choose({
                      confirmLabel: t("projects.home.browseFiles"),
                      chosen: ({ workspaceId, path }) => {
                        const visit = { workspaceId, cwd: path };
                        if (!navigation.openFolder(browser.id, visit, project.id, currentTarget)) {
                          messages.notify("warn", t("workspace.view.unavailable.title"));
                        }
                      },
                    })
                  }
                  variant="tertiary"
                  size="sm"
                >
                  <Icon name="folder-open" size="sm" {...stylex.props(styles.actionIcon)} />
                  {t("projects.home.browseFiles")}
                </Button>
              )}
              <MoreMenu
                ref={manageTrigger}
                label={t("projects.home.manage")}
                isPending={pending === "archival"}
                disabled={pending === "instructions"}
              >
                <MoreMenu.Item
                  label={t("projects.home.instructions")}
                  onAfterClose={() => {
                    if (error?.action === "instructions") setError(null);
                    setEdit({ kind: "instructions", project, text: project.instructions });
                  }}
                />
                <MoreMenu.Item
                  label={t("projects.rename.title")}
                  onAfterClose={() => setEdit({ kind: "name", project })}
                />
                <MoreMenu.Item
                  label={project.archived ? t("projects.home.restore") : t("projects.home.archive")}
                  onClick={() =>
                    void run("archival", () =>
                      access.commands.update(project, { archived: !project.archived }),
                    )
                  }
                />
              </MoreMenu>
            </div>
          </header>
        }
      >
        {error?.action === "archival" && <Notice status="danger">{error.message}</Notice>}
        <ProjectOverview projectId={project.id} />
      </Panel>
      <DialogPresence>
        {edit?.kind === "name" && (
          <ProjectNameDialog
            project={edit.project}
            finalFocus={manageTrigger}
            onClose={() => setEdit(null)}
          />
        )}
        {edit?.kind === "instructions" && (
          <TextEditorDialog
            open
            title={t("projects.home.instructions")}
            description={t("projects.home.instructionsDescription")}
            feedback={
              error?.action === "instructions" && <Notice status="danger">{error.message}</Notice>
            }
            value={edit.text}
            onValueChange={(text) => {
              if (error?.action === "instructions") setError(null);
              setEdit({ ...edit, text });
            }}
            submitLabel={t("projects.home.save")}
            cancelLabel={t("common.cancel")}
            isPending={pending === "instructions"}
            disabled={!dirty}
            finalFocus={manageTrigger}
            onSubmit={saveInstructions}
            onClose={() => setEdit(null)}
          />
        )}
      </DialogPresence>
    </HeadingLevel>
  );
}
