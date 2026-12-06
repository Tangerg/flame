import * as stylex from "@stylexjs/stylex";
import { basename } from "@/lib/path";
import { useT } from "@/lib/i18n/index";
import {
  resolvedWorkspaceCwd,
  useActiveSessionId,
  useActiveSessionWorkspace,
} from "@/features/agent/public/session";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import {
  useWorkspaceFolders,
  type WorkspaceFolderSummary,
} from "@/features/workspace/public/queries";
import { DropdownMenu } from "@/ui/index";
import { Icon } from "@/ui/index";
import { Button, vocab } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
interface FolderMenuContentProps {
  folders: readonly WorkspaceFolderSummary[] | undefined;
  activeCwd: string | undefined;
  loading: boolean;
  canCreate: boolean;
  onSelect: (cwd: string) => void;
  onAdd: () => void;
}

const pl = stylex.create({
  menu: { width: "min(320px, calc(100vw - 32px))" },
  trigger: {
    alignSelf: "flex-start",
    flexShrink: 0,
    maxWidth: "min(100%, 20rem)",
    marginBlockEnd: space.s2,
  },
});

function FolderMenuContent({
  folders,
  activeCwd,
  loading,
  canCreate,
  onSelect,
  onAdd,
}: FolderMenuContentProps) {
  const t = useT();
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
        folders?.map((folder) => (
          <DropdownMenu.Item
            key={folder.id}
            disabled={folder.cwdMissing || !canCreate}
            aria-current={folder.id === activeCwd ? "true" : undefined}
            onClick={() => {
              if (folder.id !== activeCwd) onSelect(folder.id);
            }}
            title={folder.cwdMissing ? t("folder.row.missing") : folder.id}
            layout="pick"
          >
            <Icon name="folder" size="sm" className={stylex.props(vocab.muted).className} />
            <span dir="auto" {...stylex.props(vocab.truncate)}>
              {folder.name}
            </span>
            {folder.id === activeCwd ? (
              <Icon name="check" size="xs" className={stylex.props(vocab.accent).className} />
            ) : (
              <span aria-hidden />
            )}
          </DropdownMenu.Item>
        ))
      )}
      <DropdownMenu.Item disabled={!canCreate} onClick={onAdd} layout="glyph">
        <Icon name="plus" size="sm" className={stylex.props(vocab.muted).className} />
        <span>{t("composer.folder.add")}</span>
      </DropdownMenu.Item>
    </DropdownMenu.Content>
  );
}

export function ComposerFolderPicker() {
  const t = useT();
  const sessionId = useActiveSessionId();
  const activeCwd = resolvedWorkspaceCwd(useActiveSessionWorkspace());
  const folders = useWorkspaceFolders();
  const actions = useWorkIndexActions();
  if (sessionId && !activeCwd) return null;

  const folderName = activeCwd
    ? (folders.data?.find((folder) => folder.id === activeCwd)?.name ?? basename(activeCwd))
    : undefined;
  const opensDirectory = folders.isSuccess && folders.data.length === 0;
  const trigger = (
    <Button
      type="button"
      size="sm"
      variant="soft"
      press="none"
      disabled={!actions.canCreateSessionInFolder}
      aria-label={folderName ? t("composer.folder.change", { folder: folderName }) : undefined}
      aria-haspopup={opensDirectory ? "dialog" : undefined}
      onClick={opensDirectory ? actions.chooseSessionFolder : undefined}
      className={stylex.props(pl.trigger, vocab.min).className}
      title={activeCwd}
    >
      <Icon name="folder" size="sm" className={stylex.props(vocab.hold).className} />
      <span dir="auto" {...stylex.props(vocab.truncate)}>
        {folderName ?? t("composer.folder.choose")}
      </span>
      {!opensDirectory && (
        <Icon name="chevron-down" size="xs" className={stylex.props(vocab.hold, vocab.muted).className} />
      )}
    </Button>
  );

  if (opensDirectory) return trigger;

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger disabled={!actions.canCreateSessionInFolder} render={trigger} />
      <FolderMenuContent
        folders={folders.data}
        activeCwd={activeCwd}
        loading={folders.isPending}
        canCreate={actions.canCreateSessionInFolder}
        onSelect={actions.startSessionInFolder}
        onAdd={actions.chooseSessionFolder}
      />
    </DropdownMenu.Root>
  );
}
