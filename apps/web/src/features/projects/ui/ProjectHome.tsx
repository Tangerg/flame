import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import {
  Button,
  HeadingLevel,
  Panel,
  PanelSection,
  PanelTitle,
  TextArea,
  vocab,
  SystemMessage,
} from "@flame/ui";
import { DataError } from "@/ui/index";
import { AgentRow } from "@/ui/agent/index";
import { labelText, useT } from "@/lib/i18n/index";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { formatRelative } from "@/lib/i18n/relativeTime";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useAgent } from "@/features/agent/public/agent";
import { sessionDisplayTitle, useAgentSessions } from "@/features/agent/public/session";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useStartProjectSession } from "@/features/projects/application/startProjectSession";
import { selectWorkspaceChat } from "@/features/workspace/public/navigation";
import type { ProjectCommandTarget } from "@/features/projects/application/projectCommands";
import { useProjectsAccess } from "@/features/projects/application/projectsContext";
import { useProjectHomeTarget } from "@/features/projects/application/projectHome";
import { useProjects, type ProjectSummary } from "@/features/projects/application/projectQueries";
import { ProjectNameDialog } from "@/features/projects/ui/ProjectNameDialog";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  header: { display: "grid", gap: space.s3 },
  actions: { display: "flex", flexWrap: "wrap", gap: space.s2 },
  instructions: { display: "grid", gap: space.s2 },
  save: { display: "flex", justifyContent: "flex-end", gap: space.s2 },
  sessions: { display: "grid", gap: space.s0_5 },
  stamp: { color: color.fgFaint, fontVariantNumeric: "tabular-nums" },
});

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
  const startSession = useStartProjectSession();
  const [renaming, setRenaming] = useState<ProjectSummary | null>(null);
  const [draft, setDraft] = useState<{ target: ProjectCommandTarget; text: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const dirty = draft !== null && draft.text.trim() !== project.instructions;

  const run = async (change: () => Promise<unknown>) => {
    setSaving(true);
    setError(null);
    try {
      await change();
    } catch (cause) {
      setError(rpcErrorText(cause) ?? t("projects.error.save"));
    } finally {
      setSaving(false);
    }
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
              <Button variant="primary" size="sm" onClick={() => startSession(project.id)}>
                {t("projects.home.newSession")}
              </Button>
              {projectViews.map((view) => (
                <Button
                  key={view.id}
                  variant="ghost"
                  size="sm"
                  onClick={(event) =>
                    workspace.navigation.openViewInDock(view.id, event.currentTarget, project.id)
                  }
                >
                  {labelText(view.title)}
                </Button>
              ))}
              <Button variant="ghost" size="sm" onClick={() => setRenaming(project)}>
                {t("projects.rename.title")}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                pending={saving}
                onClick={() =>
                  void run(() => access.commands.update(project, { archived: !project.archived }))
                }
              >
                {project.archived ? t("projects.home.restore") : t("projects.home.archive")}
              </Button>
            </div>
          </header>
        }
      >
        {error && <SystemMessage variant="error">{error}</SystemMessage>}
        <PanelSection title={t("projects.home.instructions")}>
          <div {...stylex.props(styles.instructions)}>
            <TextArea
              autosize
              aria-label={t("projects.home.instructions")}
              placeholder={t("projects.home.instructionsPlaceholder")}
              value={draft?.text ?? project.instructions}
              readOnly={saving}
              onChange={(event) => {
                const text = event.target.value;
                setDraft((current) =>
                  text === project.instructions
                    ? null
                    : { target: current?.target ?? project, text },
                );
              }}
            />
            {dirty && (
              <div {...stylex.props(styles.save)}>
                <Button variant="ghost" size="sm" onClick={() => setDraft(null)}>
                  {t("common.cancel")}
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  pending={saving}
                  onClick={() =>
                    void run(async () => {
                      await access.commands.update(draft.target, {
                        instructions: draft.text.trim(),
                      });
                      setDraft((current) => (current === draft ? null : current));
                    })
                  }
                >
                  {t("projects.home.save")}
                </Button>
              </div>
            )}
          </div>
        </PanelSection>
        <PanelSection title={t("projects.home.sessions")}>
          <ProjectSessions projectId={project.id} onOpen={open} />
        </PanelSection>
      </Panel>
      {renaming && <ProjectNameDialog project={renaming} onClose={() => setRenaming(null)} />}
    </HeadingLevel>
  );
}
