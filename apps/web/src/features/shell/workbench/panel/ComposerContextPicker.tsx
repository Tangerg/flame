import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { useT } from "@/lib/i18n/index";
import {
  type AgentSessionSummary,
  useActiveSession,
  useActiveSessionId,
  useRelocateSession,
} from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { MoveToProjectDialog, useProjects } from "@/features/projects/public/projects";
import {
  useWorkspaceFolders,
  type WorkspaceFolderSummary,
} from "@/features/workspace/public/queries";
import { Icon } from "@/ui/index";
import { PathLabel } from "@/ui/atoms/path-label";
import { Button, vocab, Dropdown } from "@flame/ui";
import { color, space, type } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { ComposerEnvironment } from "./SessionEnvironment";
interface FolderMenuContentProps {
  folders: readonly WorkspaceFolderSummary[] | undefined;
  activeWorkspaceId: string | undefined;
  loading: boolean;
  enabled: boolean;
  onSelect: (workspaceId: string) => void;
  onAdd: () => void;
}

const pl = stylex.create({
  context: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    justifyContent: "space-between",
    columnGap: space.s3,
    rowGap: space.s1,
    marginBlockStart: space.s1_5,
    paddingInline: "var(--composer-editor-start)",
    flexShrink: 0,
  },
  controls: {
    display: "flex",
    minWidth: 0,
    flexWrap: "wrap",
    alignItems: "center",
    marginInlineStart: `calc(-1 * ${space.s2})`,
    gap: space.s1,
  },
  menu: { width: "min(320px, calc(100vw - 32px))" },
  choice: {
    display: "flex",
    alignItems: "baseline",
    justifyContent: "space-between",
    minWidth: 0,
    gap: space.s2,
  },
  unavailable: { flexShrink: 0, maxWidth: "75%" },
  trigger: {
    maxWidth: "min(100%, 20rem)",
    paddingInline: space.s2,
    paddingBlock: space.s0_5,
    gap: space.s1_5,
  },
  choose: { "--button-fg": color.accentSoftForeground },
});

function FolderMenuContent({
  folders,
  activeWorkspaceId,
  loading,
  enabled,
  onSelect,
  onAdd,
}: FolderMenuContentProps) {
  const t = useT();
  const orderedFolders = folders
    ?.slice()
    .sort((left, right) => Number(Boolean(left.cwdMissing)) - Number(Boolean(right.cwdMissing)));
  return (
    <Dropdown.Popover placement="top start" className={stylex.props(pl.menu).className}>
      <Dropdown.Menu>
        {loading && !folders ? (
          <Dropdown.Item disabled>
            <Icon name="folder" size="sm" className={stylex.props(vocab.faint).className} />
            <span>{t("common.loading")}</span>
          </Dropdown.Item>
        ) : (
          orderedFolders?.map((folder) => (
            <Dropdown.Item
              key={folder.id}
              disabled={folder.cwdMissing || !enabled}
              aria-current={folder.id === activeWorkspaceId ? "true" : undefined}
              onClick={() => {
                if (folder.id !== activeWorkspaceId) onSelect(folder.id);
              }}
              title={folder.path}
            >
              <Icon name="folder" size="sm" className={stylex.props(vocab.muted).className} />
              <span {...stylex.props(pl.choice)}>
                <PathLabel suffix={folder.name} />
                {folder.cwdMissing && (
                  <span {...stylex.props(pl.unavailable, vocab.truncate, type.uiXs)}>
                    {t("folder.row.missing")}
                  </span>
                )}
              </span>
              {folder.id === activeWorkspaceId ? (
                <Icon name="check" size="xs" className={stylex.props(vocab.accent).className} />
              ) : (
                <span aria-hidden />
              )}
            </Dropdown.Item>
          ))
        )}
        <Dropdown.Item disabled={!enabled} onClick={onAdd}>
          <Icon name="plus" size="sm" className={stylex.props(vocab.muted).className} />
          <span>{t("composer.folder.add")}</span>
        </Dropdown.Item>
      </Dropdown.Menu>
    </Dropdown.Popover>
  );
}

export function ComposerContextPicker() {
  const t = useT();
  const sessionId = useActiveSessionId();
  const session = useActiveSession();
  if (sessionId && !session) return null;
  return (
    <div
      key={sessionId}
      role="group"
      aria-label={t("session.environment.label")}
      {...stylex.props(pl.context)}
    >
      <div {...stylex.props(pl.controls)}>
        <ComposerFolderPicker session={session} />
        {session?.projectId && <ComposerProjectPicker session={session} />}
      </div>
      <ComposerEnvironment
        workspaceId={
          session?.workspace.availability === "available" ? session.workspace.id : undefined
        }
      />
    </div>
  );
}

function ComposerFolderPicker({ session }: { session?: AgentSessionSummary }) {
  const t = useT();
  const activeWorkspaceId = session?.workspace.id;
  const path = session?.workspace.path;
  const folders = useWorkspaceFolders();
  const folderName = activeWorkspaceId
    ? (folders.data?.find((folder) => folder.id === activeWorkspaceId)?.name ??
      (path ? (workspaceLabels([path]).get(path) ?? path) : undefined))
    : undefined;
  const actions = useWorkIndexActions();
  const directory = useWorkingDirectory();
  const relocate = useRelocateSession();
  const canRelocate = useRuntimeCapability("relocate");
  const [busy, setBusy] = useState(false);
  const canChange = actions.canCreateSession && (!session || canRelocate);
  const enabled = canChange && !busy;
  const chooseFolder = () => {
    if (!enabled) return;
    if (!session) actions.chooseSessionFolder();
    else
      directory.open({
        kind: "relocate",
        sessionId: session.id,
        projectId: session.projectId,
        version: session.version,
      });
  };
  const selectFolder = async (workspaceId: string) => {
    if (!enabled) return;
    if (!session) {
      actions.startSessionInFolder({ workspaceId });
      return;
    }
    setBusy(true);
    try {
      await relocate(session.id, session.version, { workspaceId });
    } finally {
      setBusy(false);
    }
  };

  const opensDirectory = folders.isSuccess && folders.data.length === 0;
  const trigger = (
    <Button
      type="button"
      disabled={!canChange}
      aria-label={folderName ? t("composer.folder.change", { folder: folderName }) : undefined}
      aria-haspopup={opensDirectory ? "dialog" : undefined}
      title={path}
      onClick={opensDirectory ? chooseFolder : undefined}
      className={stylex.props(pl.trigger, vocab.min, !folderName && pl.choose).className}
      variant="ghost"
      size="sm"
      isPending={busy}
    >
      <Icon name="folder" size="sm" className={stylex.props(vocab.hold).className} />
      {folderName ? <PathLabel suffix={folderName} /> : <span>{t("composer.folder.choose")}</span>}
      {!opensDirectory && (
        <Icon
          name="chevron-down"
          size="xs"
          className={stylex.props(vocab.hold, vocab.muted).className}
        />
      )}
    </Button>
  );

  if (opensDirectory) return trigger;

  return (
    <Dropdown>
      <Dropdown.Trigger disabled={!canChange} render={trigger} />
      <FolderMenuContent
        folders={folders.data}
        activeWorkspaceId={activeWorkspaceId}
        loading={folders.isPending}
        enabled={enabled}
        onSelect={(workspaceId) => void selectFolder(workspaceId)}
        onAdd={chooseFolder}
      />
    </Dropdown>
  );
}

function ComposerProjectPicker({ session }: { session: AgentSessionSummary }) {
  const t = useT();
  const projects = useProjects();
  const canChange = useRuntimeCommandsAvailable();
  const trigger = useRef<HTMLButtonElement>(null);
  const [moving, setMoving] = useState(false);
  const project = projects.data?.find((candidate) => candidate.id === session.projectId);
  const name = project?.name ?? t(projects.isPending ? "common.loading" : "projects.unknown");

  return (
    <>
      <Button
        ref={trigger}
        type="button"
        aria-label={t("composer.project.change", { project: name })}
        aria-haspopup="dialog"
        disabled={!canChange}
        title={t("projects.move.title")}
        className={stylex.props(pl.trigger, vocab.min).className}
        onClick={() => setMoving(true)}
        variant="ghost"
        size="sm"
      >
        <Icon name="blocks" size="sm" className={stylex.props(vocab.hold).className} />
        <span dir="auto" {...stylex.props(vocab.truncate)}>
          {name}
        </span>
      </Button>
      {moving && (
        <MoveToProjectDialog
          session={{
            ...session,
            workspacePath: session.workspace.path,
          }}
          finalFocus={trigger}
          onClose={() => setMoving(false)}
        />
      )}
    </>
  );
}
