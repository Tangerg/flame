import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Button,
  DropdownMenu,
  HeadingLevel,
  Panel,
  PanelSection,
  PanelTitle,
  TextEditorDialog,
  vocab,
  SystemMessage,
} from "@flame/ui";
import { DataError, Icon } from "@/ui/index";
import { AgentRow } from "@/ui/agent/index";
import { labelText, useT } from "@/lib/i18n/index";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { formatRelative } from "@/lib/i18n/relativeTime";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useAgent } from "@/features/agent/public/agent";
import { sessionDisplayTitle, useAgentSessions } from "@/features/agent/public/session";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { selectWorkspaceChat } from "@/features/workspace/public/navigation";
import { useProjectsAccess } from "@/features/projects/application/projectsContext";
import { useProjectHomeTarget } from "@/features/projects/application/projectHome";
import { useProjects, type ProjectSummary } from "@/features/projects/application/projectQueries";
import { ProjectNameDialog } from "@/features/projects/ui/ProjectNameDialog";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  header: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: space.s3 },
  actions: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: space.s1 },
  sessions: { display: "grid", gap: space.s0_5 },
  stamp: { color: color.fgFaint, fontVariantNumeric: "tabular-nums" },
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

function ProjectSessions({
  projectId,
  onOpen,
}: {
  projectId: string;
  onOpen: (sessionId: string) => void;
}) {
  const t = useT();
  const sessions = useAgentSessions();
  const members = (sessions.data ?? [])
    .filter((session) => session.projectId === projectId)
    .sort((a, b) => (a.time === b.time ? 0 : a.time < b.time ? 1 : -1));
  if (members.length === 0) {
    if (sessions.isError) {
      return (
        <DataError
          failure={sessions.error}
          size="compact"
          onRetry={() => void sessions.refetch()}
        />
      );
    }
    if (sessions.isPending || sessions.isFetching) {
      return <p role="status">{t("common.loading")}</p>;
    }
    return <p {...stylex.props(vocab.muted, typeStep.uiSm)}>{t("projects.home.noSessions")}</p>;
  }
  return (
    <div {...stylex.props(styles.sessions)}>
      {members.map((session) => (
        <AgentRow
          key={session.id}
          icon="chat"
          onClick={() => onOpen(session.id)}
          trailing={
            <span {...stylex.props(styles.stamp, typeStep.uiXs)}>
              {formatRelative(session.time)}
            </span>
          }
        >
          {sessionDisplayTitle(t, session.title)}
        </AgentRow>
      ))}
    </div>
  );
}

function LoadedProjectHome({ project }: { project: ProjectSummary }) {
  const t = useT();
  const access = useProjectsAccess();
  const agent = useAgent();
  const workspace = useWorkspace();
  const projectViews = useWorkspaceViews().filter((view) => view.projectView);
  const actions = useWorkIndexActions();
  const [edit, setEdit] = useState<ProjectEdit | null>(null);
  const [pending, setPending] = useState<ProjectAction | null>(null);
  const toolsTrigger = useRef<HTMLButtonElement>(null);
  const manageTrigger = useRef<HTMLButtonElement>(null);
  const [error, setError] = useState<{ action: ProjectAction; message: string } | null>(null);
  const instructions = edit?.kind === "instructions" ? edit : null;
  const dirty =
    instructions !== null && instructions.text.trim() !== instructions.project.instructions.trim();
  const toolsLabel = t("projects.home.tools");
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
  const open = (sessionId: string) => {
    agent.selectAgentSession(sessionId);
    selectWorkspaceChat(workspace);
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
              <Button
                variant="primary"
                size="sm"
                disabled={!actions.canCreateSession}
                onClick={() => actions.createSession(project.id)}
              >
                {t("projects.home.newSession")}
              </Button>
              {projectViews.length > 0 && (
                <DropdownMenu.Root>
                  <DropdownMenu.Trigger
                    ref={toolsTrigger}
                    render={<Button variant="ghost" size="sm" />}
                  >
                    {toolsLabel}
                    <Icon name="chevron-down" size="xs" />
                  </DropdownMenu.Trigger>
                  <DropdownMenu.Content align="end" sideOffset={4} aria-label={toolsLabel}>
                    {projectViews.map((view) => (
                      <DropdownMenu.Item
                        key={view.id}
                        onClick={() =>
                          workspace.navigation.openViewInDock(
                            view.id,
                            toolsTrigger.current ?? undefined,
                            project.id,
                          )
                        }
                      >
                        {labelText(view.title)}
                      </DropdownMenu.Item>
                    ))}
                  </DropdownMenu.Content>
                </DropdownMenu.Root>
              )}
              <DropdownMenu.Root>
                <DropdownMenu.Trigger
                  ref={manageTrigger}
                  aria-label={manageLabel}
                  render={
                    <Button variant="ghost" size="icon-sm" pending={pending === "archival"} />
                  }
                >
                  <Icon name="more" size="sm" />
                </DropdownMenu.Trigger>
                <DropdownMenu.Content align="end" sideOffset={4} aria-label={manageLabel}>
                  <DropdownMenu.Item
                    disabled={pending !== null}
                    onClick={() => {
                      if (error?.action === "instructions") setError(null);
                      setEdit({ kind: "instructions", project, text: project.instructions });
                    }}
                  >
                    {t("projects.home.instructions")}
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    disabled={pending !== null}
                    onClick={() => setEdit({ kind: "name", project })}
                  >
                    {t("projects.rename.title")}
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    disabled={pending !== null}
                    onClick={() =>
                      void run("archival", () =>
                        access.commands.update(project, { archived: !project.archived }),
                      )
                    }
                  >
                    {project.archived ? t("projects.home.restore") : t("projects.home.archive")}
                  </DropdownMenu.Item>
                </DropdownMenu.Content>
              </DropdownMenu.Root>
            </div>
          </header>
        }
      >
        {error?.action === "archival" && (
          <SystemMessage variant="error">{error.message}</SystemMessage>
        )}
        <PanelSection title={t("projects.home.sessions")}>
          <ProjectSessions projectId={project.id} onOpen={open} />
        </PanelSection>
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
