import * as stylex from "@stylexjs/stylex";
import { useState, type ComponentProps, type ReactElement } from "react";
import { Dropdown, vocab } from "@flame/ui";
import { type } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { type AgentSessionSummary, useRelocateSession } from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { PathLabel } from "@/ui/atoms/path-label";

const styles = stylex.create({
  menu: { width: "min(320px, calc(100vw - 32px))" },
  unavailable: { flexShrink: 0, maxWidth: "75%", marginInlineStart: "auto" },
});

export interface FolderTrigger {
  /** Shortest name that tells the chosen folder apart; undefined before a choice. */
  name: string | undefined;
  busy: boolean;
  hasMenu: boolean;
  props: {
    disabled: boolean;
    title: string | undefined;
    "aria-haspopup": "dialog" | undefined;
    onClick: (() => void) | undefined;
  };
}

/** Chooses where a new session works. With no known folder the trigger opens the directory dialog. */
export function FolderPicker({
  session,
  placement,
  children,
}: {
  session: AgentSessionSummary | undefined;
  placement: ComponentProps<typeof Dropdown.Popover>["placement"];
  children: (trigger: FolderTrigger) => ReactElement;
}) {
  const t = useT();
  const activeId = session?.workspace.id;
  const path = session?.workspace.path;
  const folders = useWorkspaceFolders();
  const actions = useWorkIndexActions();
  const directory = useWorkingDirectory();
  const relocate = useRelocateSession();
  const canRelocate = useRuntimeCapability("relocate");
  const [busy, setBusy] = useState(false);
  const canChange = actions.canCreateSession && (!session || canRelocate);
  const enabled = canChange && !busy;

  const browse = () => {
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
  const select = async (workspaceId: string) => {
    if (!enabled || workspaceId === activeId) return;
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

  const hasMenu = !(folders.isSuccess && folders.data.length === 0);
  const trigger = children({
    name: activeId
      ? (folders.data?.find((folder) => folder.id === activeId)?.name ??
        (path ? (workspaceLabels([path]).get(path) ?? path) : undefined))
      : undefined,
    busy,
    hasMenu,
    props: {
      disabled: !canChange,
      title: path,
      "aria-haspopup": hasMenu ? undefined : "dialog",
      onClick: hasMenu ? undefined : browse,
    },
  });
  if (!hasMenu) return trigger;

  const available = folders.data
    ?.slice()
    .sort((left, right) => Number(Boolean(left.cwdMissing)) - Number(Boolean(right.cwdMissing)));
  return (
    <Dropdown>
      <Dropdown.Trigger disabled={!canChange} render={trigger} />
      <Dropdown.Popover
        placement={placement}
        aria-label={t("composer.folder.choose")}
        className={stylex.props(styles.menu).className}
      >
        <Dropdown.Menu>
          {folders.isPending ? (
            <Dropdown.Item disabled>
              <Icon name="folder" size="sm" className={stylex.props(vocab.faint).className} />
              <span>{t("common.loading")}</span>
            </Dropdown.Item>
          ) : (
            <Dropdown.Section
              selectionMode="single"
              selectedKeys={activeId ? [activeId] : []}
              onSelectionChange={([id]) => {
                if (id) void select(id);
              }}
            >
              {available?.map((folder) => (
                <Dropdown.Item
                  key={folder.id}
                  id={folder.id}
                  textValue={folder.name}
                  disabled={folder.cwdMissing || !enabled}
                  title={folder.path}
                >
                  <Icon name="folder" size="sm" className={stylex.props(vocab.muted).className} />
                  <PathLabel suffix={folder.name} />
                  {folder.cwdMissing && (
                    <span {...stylex.props(styles.unavailable, vocab.truncate, type.uiXs)}>
                      {t("folder.row.missing")}
                    </span>
                  )}
                  <Dropdown.ItemIndicator
                    placement="end"
                    className={stylex.props(vocab.accent).className}
                  />
                </Dropdown.Item>
              ))}
            </Dropdown.Section>
          )}
          <Dropdown.Item disabled={!enabled} onClick={browse}>
            <Icon name="plus" size="sm" className={stylex.props(vocab.muted).className} />
            <span>{t("composer.folder.add")}</span>
          </Dropdown.Item>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
