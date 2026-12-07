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
import { DropdownMenu } from "@/ui/index";
import { Icon } from "@/ui/index";
import { Button, vocab } from "@flame/ui";
import { space, type } from "@flame/ui/tokens.stylex";
import { ComposerEnvironment } from "./SessionEnvironment";
interface FolderMenuContentProps {
  folders: readonly WorkspaceFolderSummary[] | undefined;
  activeCwd: string | undefined;
  loading: boolean;
  enabled: boolean;
  onSelect: (cwd: string) => void;
  onAdd: () => void;
}

const pl = stylex.create({
  context: { display: "grid", gap: space.s1, marginBlockEnd: space.s2 },
  controls: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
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
    alignSelf: "flex-start",
    maxWidth: "100%",
  },
  project: {
    maxWidth: "min(100%, 20rem)",
  },
  path: { minWidth: 0, textAlign: "start", overflowWrap: "anywhere" },
});

function FolderMenuContent({
  folders,
  activeCwd,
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
    <DropdownMenu.Content
      side="top"
      align="start"
      sideOffset={8}
      className={stylex.props(pl.menu).className}
    >
      {loading && !folders ? (
        <DropdownMenu.Item disabled layout="glyph">
          <Icon name="folder" size="sm" className={stylex.props(vocab.faint).className} />
          <span>{t("common.loading")}</span>
        </DropdownMenu.Item>
      ) : (
        orderedFolders?.map((folder) => (
          <DropdownMenu.Item
            key={folder.id}
            disabled={folder.cwdMissing || !enabled}
            aria-current={folder.id === activeCwd ? "true" : undefined}
            onClick={() => {
              if (folder.id !== activeCwd) onSelect(folder.id);
            }}
            title={folder.id}
            layout="pick"
          >
            <Icon name="folder" size="sm" className={stylex.props(vocab.muted).className} />
            <span {...stylex.props(pl.choice)}>
              <span dir="auto" {...stylex.props(vocab.truncate)}>
                {folder.name}
              </span>
              {folder.cwdMissing && (
                <span {...stylex.props(pl.unavailable, vocab.truncate, type.uiXs)}>
                  {t("folder.row.missing")}
                </span>
              )}
            </span>
            {folder.id === activeCwd ? (
              <Icon name="check" size="xs" className={stylex.props(vocab.accent).className} />
            ) : (
              <span aria-hidden />
            )}
          </DropdownMenu.Item>
        ))
      )}
      <DropdownMenu.Item disabled={!enabled} onClick={onAdd} layout="glyph">
        <Icon name="plus" size="sm" className={stylex.props(vocab.muted).className} />
        <span>{t("composer.folder.add")}</span>
      </DropdownMenu.Item>
    </DropdownMenu.Content>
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
        {session && <ComposerProjectPicker session={session} />}
      </div>
      <ComposerEnvironment
        path={session?.workspace.availability === "available" ? session.workspace.path : undefined}
      />
    </div>
  );
}

function ComposerFolderPicker({ session }: { session?: AgentSessionSummary }) {
  const t = useT();
  const activeCwd = session?.workspace.path;
  const folders = useWorkspaceFolders();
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
        revision: session.revision,
      });
  };
  const selectFolder = async (cwd: string) => {
    if (!enabled) return;
    if (!session) {
      actions.startSessionInFolder(cwd);
      return;
    }
    setBusy(true);
    try {
      await relocate(session.id, session.revision, cwd);
    } finally {
      setBusy(false);
    }
  };

  const opensDirectory = folders.isSuccess && folders.data.length === 0;
  const trigger = (
    <Button
      type="button"
      size="sm"
      variant="soft"
      press="none"
      disabled={!canChange}
      pending={busy}
      aria-label={activeCwd ? t("composer.folder.change", { folder: activeCwd }) : undefined}
      aria-haspopup={opensDirectory ? "dialog" : undefined}
      onClick={opensDirectory ? chooseFolder : undefined}
      className={stylex.props(pl.trigger, vocab.min).className}
    >
      <Icon name="folder" size="sm" className={stylex.props(vocab.hold).className} />
      {activeCwd ? (
        <bdi dir="ltr" {...stylex.props(pl.path)}>
          {activeCwd}
        </bdi>
      ) : (
        <span>{t("composer.folder.choose")}</span>
      )}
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
    <DropdownMenu.Root>
      <DropdownMenu.Trigger disabled={!canChange} render={trigger} />
      <FolderMenuContent
        folders={folders.data}
        activeCwd={activeCwd}
        loading={folders.isPending}
        enabled={enabled}
        onSelect={(cwd) => void selectFolder(cwd)}
        onAdd={chooseFolder}
      />
    </DropdownMenu.Root>
  );
}

function ComposerProjectPicker({ session }: { session: AgentSessionSummary }) {
  const t = useT();
  const projects = useProjects();
  const canChange = useRuntimeCommandsAvailable();
  const trigger = useRef<HTMLButtonElement>(null);
  const [moving, setMoving] = useState(false);
  const project = projects.data?.find((candidate) => candidate.id === session.projectId);
  const name = session.projectId
    ? (project?.name ?? t(projects.isPending ? "common.loading" : "projects.unknown"))
    : t("projects.move.none");

  return (
    <>
      <Button
        ref={trigger}
        type="button"
        size="sm"
        variant="soft"
        press="none"
        aria-label={t("composer.project.change", { project: name })}
        aria-haspopup="dialog"
        disabled={!canChange}
        title={t("projects.move.title")}
        className={stylex.props(pl.trigger, pl.project, vocab.min).className}
        onClick={() => setMoving(true)}
      >
        <Icon name="blocks" size="sm" className={stylex.props(vocab.hold).className} />
        <span dir="auto" {...stylex.props(vocab.truncate)}>
          {name}
        </span>
      </Button>
      {moving && (
        <MoveToProjectDialog
          session={{ ...session, workspacePath: session.workspace.path }}
          finalFocus={trigger}
          onClose={() => setMoving(false)}
        />
      )}
    </>
  );
}
