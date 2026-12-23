import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Button,
  HeadingLevel,
  Panel,
  PanelTitle,
  TextEditorDialog,
  Alert,
  Dropdown,
} from "@flame/ui";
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
import { ProjectNameDialog } from "@/features/projects/ui/ProjectNameDialog";
import { ProjectOverview } from "@/features/projects/ui/ProjectOverview";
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
  if (!project)
    return (
      <p role="status">
        {projects.isPending || projects.isFetching
          ? t("common.loading")
          : t("projects.home.missing")}
      </p>
    );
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
  const manageLabel = t("projects.home.manage");
  const saveLabel = t("projects.home.save");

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
                        if (!navigation.openFolder(browser.id, visit, project.id, currentTarget))
                          messages.notify("warn", t("workspace.view.unavailable.title"));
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
              <Dropdown>
                <Button
                  variant="ghost"
                  size="sm"
                  isIconOnly
                  isPending={pending === "archival"}
                  ref={manageTrigger}
                  aria-label={manageLabel}
                >
                  <Icon name="more" size="sm" />
                </Button>
                <Dropdown.Popover placement="bottom end" aria-label={manageLabel}>
                  <Dropdown.Menu>
                    <Dropdown.Item
                      disabled={pending !== null}
                      onClick={() => {
                        if (error?.action === "instructions") setError(null);
                        setEdit({ kind: "instructions", project, text: project.instructions });
                      }}
                    >
                      {t("projects.home.instructions")}
                    </Dropdown.Item>
                    <Dropdown.Item
                      disabled={pending !== null}
                      onClick={() => setEdit({ kind: "name", project })}
                    >
                      {t("projects.rename.title")}
                    </Dropdown.Item>
                    <Dropdown.Item
                      disabled={pending !== null}
                      onClick={() =>
                        void run("archival", () =>
                          access.commands.update(project, { archived: !project.archived }),
                        )
                      }
                    >
                      {project.archived ? t("projects.home.restore") : t("projects.home.archive")}
                    </Dropdown.Item>
                  </Dropdown.Menu>
                </Dropdown.Popover>
              </Dropdown>
            </div>
          </header>
        }
      >
        {error?.action === "archival" && (
          <Alert status="danger">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>{error.message}</Alert.Description>
            </Alert.Content>
          </Alert>
        )}
        <ProjectOverview projectId={project.id} />
      </Panel>
      {edit?.kind === "name" && (
        <ProjectNameDialog
          project={edit.project}
          finalFocus={manageTrigger}
          onClose={() => setEdit(null)}
        />
      )}
      <TextEditorDialog
        open={instructions !== null}
        onOpenChange={(open) => {
          if (!open) setEdit(null);
        }}
        title={t("projects.home.instructions")}
        description={t("projects.home.instructionsDescription")}
        closeLabel={t("common.close")}
        cancelLabel={t("common.cancel")}
        saveLabel={saveLabel}
        savingLabel={saveLabel}
        finalFocus={manageTrigger}
        value={instructions?.text ?? ""}
        onChange={(text) => {
          if (error?.action === "instructions") setError(null);
          setEdit((current) => (current?.kind === "instructions" ? { ...current, text } : current));
        }}
        busy={pending === "instructions"}
        saveDisabled={!dirty}
        error={error?.action === "instructions" ? error.message : undefined}
        onSave={saveInstructions}
      />
    </HeadingLevel>
  );
}
