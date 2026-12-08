import { type CapturedSession } from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import { type ReactElement, type RefObject, useRef, useState } from "react";
import { IconButton, useContentVisible, vocab } from "@flame/ui";
import {
  isSessionHidden,
  sessionDisplayTitle,
  useDeleteSession,
  useHiddenSessions,
  useSetSessionHidden,
  useToggleFavorite,
  type SessionListEntry,
} from "@/features/agent/public/session";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import {
  SESSION_ACTION,
  type SessionActionSpec,
} from "@/features/navigation/public/sessionActions";
import { SessionActionDialog } from "@/features/navigation/ui/SessionActionDialog";
import { SessionForkDialog } from "@/features/navigation/ui/SessionForkDialog";
import { useNotifications } from "@/features/notifications/public/notifier";
import { MoveToProjectDialog, useProjects } from "@/features/projects/public/projects";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { writeToClipboard } from "@/lib/clipboard";
import { useLocale, useT } from "@/lib/i18n/index";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { ConfirmDialog, ContextMenu, DropdownMenu, Icon } from "@/ui/index";
import { iconGlyph, type IconName } from "@/ui/icons/index";

interface SessionTarget extends CapturedSession, Omit<SessionListEntry, "id"> {
  projectId?: string;
  favorite?: boolean;
  workspacePath: string;
}

interface MenuAction {
  id: string;
  icon: IconName;
  label: string;
  disabled?: boolean;
  run: () => void;
}

type PendingDialog =
  | { kind: "contributed"; action: SessionActionSpec; session: CapturedSession }
  | { kind: "move" | "fork" | "delete"; session: SessionTarget };

function ActionItems({
  Menu,
  actions,
  disabled,
}: {
  Menu: typeof ContextMenu | typeof DropdownMenu;
  actions: readonly MenuAction[];
  disabled?: boolean;
}) {
  return actions.map(({ id, icon, label, disabled: unavailable, run }) => (
    <Menu.Item key={id} layout="glyph" disabled={disabled || unavailable} onClick={run}>
      <Icon name={icon} size="md" {...stylex.props(vocab.firstLine)} />
      <span {...stylex.props(vocab.wrapText)}>{label}</span>
    </Menu.Item>
  ));
}

export function SessionActionsMenu({
  session,
  renderTarget,
  finalFocus,
}: {
  session: SessionTarget;
  renderTarget: (more: ReactElement) => ReactElement;
  finalFocus?: RefObject<HTMLElement | null>;
}) {
  const t = useT();
  const locale = useLocale();
  const visible = useContentVisible();
  const available = useRuntimeCommandsAvailable();
  const { messages } = useNotifications();
  const { data: projects } = useProjects();
  const contributedActions = useExtensionPoint(SESSION_ACTION);
  const hidden = isSessionHidden(session, useHiddenSessions());
  const setSessionHidden = useSetSessionHidden();
  const toggleFavorite = useToggleFavorite();
  const remove = useDeleteSession();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const [dialog, setDialog] = useState<PendingDialog>();
  if (!visible && dialog) setDialog(undefined);

  const dismiss = () => setDialog(undefined);
  const dialogFocus = finalFocus ?? triggerRef;
  const { id, revision, title: rawTitle, workspacePath, favorite } = session;
  const title = sessionDisplayTitle(t, rawTitle);
  const actions: MenuAction[] = [
    {
      id: "pin",
      icon: "star",
      label: t(favorite ? "session.action.unpin" : "session.action.pin"),
      run: () => void toggleFavorite(id, revision, !favorite),
    },
    ...contributedActions.map((action): MenuAction => ({
      id: action.id,
      icon: "plug",
      label: presentationTitle(action.title, action.localizedTitles, locale),
      run: () =>
        setDialog({
          kind: "contributed",
          action,
          session: Object.freeze({ id, revision, title: rawTitle }),
        }),
    })),
  ];
  if (session.projectId !== undefined || projects?.some((project) => !project.archived)) {
    actions.push({
      id: "project",
      icon: "blocks",
      label: t("session.action.moveToProject"),
      run: () => setDialog({ kind: "move", session }),
    });
  }
  actions.push({
    id: "fork",
    icon: "fork",
    label: t("session.action.fork"),
    run: () => setDialog({ kind: "fork", session }),
  });
  actions.push({
    id: "visibility",
    icon: hidden ? "eye" : "archive",
    label: t(hidden ? "session.action.showInLists" : "session.action.hideFromLists"),
    disabled: session.status !== "idle",
    run: () => {
      const row = finalFocus?.current;
      const sidebar = row?.closest<HTMLElement>(".agent-drawer");
      if (!setSessionHidden(session, !hidden)) return;
      if (!hidden) messages.show({ level: "success", message: t("session.hidden.notice") });
      if (sidebar) {
        requestAnimationFrame(() => {
          const doc = sidebar.ownerDocument;
          if (!row?.isConnected && sidebar.isConnected && doc.activeElement === doc.body) {
            sidebar.focus();
          }
        });
      }
    },
  });
  const copies: MenuAction[] = [];
  if (workspacePath) {
    copies.push({
      id: "cwd",
      icon: "folder",
      label: t("session.identity.copyCwd"),
      run: () =>
        void writeToClipboard(messages.show, workspacePath, {
          successLabel: t("session.identity.copiedCwd"),
        }),
    });
  }
  copies.push({
    id: "id",
    icon: "copy",
    label: t("session.identity.copyId"),
    run: () =>
      void writeToClipboard(messages.show, id, {
        successLabel: t("session.identity.copiedId"),
      }),
  });

  const menuItems = (Menu: typeof ContextMenu | typeof DropdownMenu) => (
    <>
      <ActionItems Menu={Menu} actions={actions} disabled={!available} />
      <Menu.SubmenuRoot>
        <Menu.SubmenuTrigger layout="pick">
          <Icon name="copy" size="md" />
          <span {...stylex.props(vocab.truncate)}>{t("session.identity.copyDetails")}</span>
          <Icon name="chevron-right" size="xs" {...stylex.props(vocab.faint)} />
        </Menu.SubmenuTrigger>
        <Menu.Content side="right" align="start" sideOffset={2} alignOffset={-4}>
          <ActionItems Menu={Menu} actions={copies} />
        </Menu.Content>
      </Menu.SubmenuRoot>
      <Menu.Item
        layout="glyph"
        destructive
        disabled={!available}
        onClick={() => setDialog({ kind: "delete", session })}
      >
        <Icon name="trash" size="md" {...stylex.props(vocab.firstLine)} />
        <span {...stylex.props(vocab.wrapText)}>{t("session.action.delete")}</span>
      </Menu.Item>
    </>
  );
  const more = (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger
        render={
          <IconButton
            ref={triggerRef}
            icon={iconGlyph("more")}
            size="sm"
            data-focus-inset=""
            aria-label={t("session.row.more", { title })}
          />
        }
      />
      <DropdownMenu.Content align="start" sideOffset={4} aria-label={title}>
        {menuItems(DropdownMenu)}
      </DropdownMenu.Content>
    </DropdownMenu.Root>
  );

  return (
    <>
      <ContextMenu.Root>
        <ContextMenu.Trigger render={renderTarget(more)} />
        <ContextMenu.Content aria-label={title}>{menuItems(ContextMenu)}</ContextMenu.Content>
      </ContextMenu.Root>
      {dialog?.kind === "contributed" && (
        <SessionActionDialog
          action={dialog.action}
          session={dialog.session}
          finalFocus={dialogFocus}
          close={dismiss}
        />
      )}
      {dialog?.kind === "fork" && (
        <SessionForkDialog
          session={dialog.session}
          finalFocus={dialogFocus}
          close={dismiss}
        />
      )}
      {dialog?.kind === "move" && (
        <MoveToProjectDialog session={dialog.session} finalFocus={dialogFocus} onClose={dismiss} />
      )}
      {dialog?.kind === "delete" && (
        <ConfirmDialog
          open
          onDismiss={dismiss}
          finalFocus={dialogFocus}
          title={t("session.delete.title")}
          body={t("session.delete.body", { title: sessionDisplayTitle(t, dialog.session.title) })}
          confirmLabel={t("session.action.delete")}
          cancelLabel={t("common.cancel")}
          destructive
          onConfirm={() => {
            dismiss();
            void remove(dialog.session.id);
          }}
        />
      )}
    </>
  );
}
