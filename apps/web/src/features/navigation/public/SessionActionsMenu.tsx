import { type CapturedSession } from "@flame/component-sdk";
import { type ReactElement, type RefObject, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  useContentVisible,
  Button,
  ContextMenu,
  Dropdown,
  Label,
  Separator,
  vocab,
} from "@flame/ui";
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
import { ConfirmDialog, Icon } from "@/ui/index";
import { type IconName } from "@/ui/icons/index";

interface SessionTarget extends CapturedSession, Omit<SessionListEntry, "id"> {
  projectId?: string;
  favorite: boolean;
  workspaceId?: string;
  workspacePath: string;
  historyId: string;
  lastRootId?: string;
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
  | { kind: "move" | "fork"; session: SessionTarget }
  | { kind: "delete"; session: SessionTarget; closing?: boolean };

function ActionItems({
  Menu,
  actions,
  disabled,
}: {
  Menu: typeof ContextMenu | typeof Dropdown;
  actions: readonly MenuAction[];
  disabled?: boolean;
}) {
  return actions.map(({ id, icon, label, disabled: unavailable, run }) => (
    <Menu.Item key={id} textValue={label} disabled={disabled || unavailable} onClick={run}>
      <Icon name={icon} />
      <Label>{label}</Label>
    </Menu.Item>
  ));
}

export function SessionActionsMenu({
  session,
  renderTarget,
  renderTrigger,
  finalFocus,
}: {
  session: SessionTarget;
  renderTarget: (more: ReactElement) => ReactElement;
  renderTrigger?: (ref: RefObject<HTMLButtonElement | null>, label: string) => ReactElement;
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
  const { id, version, title: rawTitle, workspacePath, favorite } = session;
  const title = sessionDisplayTitle(t, rawTitle);
  const actions: MenuAction[] = [
    {
      id: "pin",
      icon: favorite ? "pin-off" : "pin",
      label: t(favorite ? "session.action.unpin" : "session.action.pin"),
      run: () => void toggleFavorite(id, !favorite),
    },
    ...contributedActions.map((action): MenuAction => ({
      id: action.id,
      icon: "edit",
      label: presentationTitle(action.title, action.localizedTitles, locale),
      run: () =>
        setDialog({
          kind: "contributed",
          action,
          session: Object.freeze({ id, historyId: session.historyId, version, title: rawTitle }),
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
    icon: hidden ? "eye" : "eye-off",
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

  const menuItems = (Menu: typeof ContextMenu | typeof Dropdown) => (
    <>
      <ActionItems Menu={Menu} actions={actions} disabled={!available} />
      <Separator />
      <Menu.SubmenuTrigger>
        <Menu.Item textValue={t("session.identity.copyDetails")}>
          <Icon name="copy" />
          <Label>{t("session.identity.copyDetails")}</Label>
          <Menu.SubmenuIndicator />
        </Menu.Item>
        <Menu.Popover placement="right top">
          <Menu.Menu>
            <ActionItems Menu={Menu} actions={copies} />
          </Menu.Menu>
        </Menu.Popover>
      </Menu.SubmenuTrigger>
      <Separator />
      <Menu.Item
        variant="danger"
        textValue={t("session.action.delete")}
        disabled={!available}
        onClick={() => setDialog({ kind: "delete", session })}
      >
        <Icon name="trash" />
        <Label>{t("session.action.delete")}</Label>
      </Menu.Item>
    </>
  );
  // The menu follows its Session as activity reorders the list. A submenu
  // moving under a stationary pointer must not replace keyboard focus.
  const triggerLabel = t("session.row.more", { title });
  const more = (
    <Dropdown highlightItemOnHover={false}>
      {renderTrigger ? (
        renderTrigger(triggerRef, triggerLabel)
      ) : (
        <Button
          ref={triggerRef}
          data-focus-inset=""
          aria-label={triggerLabel}
          {...stylex.props(vocab.hold)}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon name="more" size="sm" />
        </Button>
      )}
      <Dropdown.Popover placement="bottom start" aria-label={title}>
        <Dropdown.Menu>{menuItems(Dropdown)}</Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );

  return (
    <>
      <ContextMenu>
        <ContextMenu.Trigger render={renderTarget(more)} />
        <ContextMenu.Popover aria-label={title}>
          <ContextMenu.Menu>{menuItems(ContextMenu)}</ContextMenu.Menu>
        </ContextMenu.Popover>
      </ContextMenu>
      {dialog?.kind === "contributed" && (
        <SessionActionDialog
          action={dialog.action}
          session={dialog.session}
          finalFocus={dialogFocus}
          close={dismiss}
        />
      )}
      {dialog?.kind === "fork" && (
        <SessionForkDialog session={dialog.session} finalFocus={dialogFocus} close={dismiss} />
      )}
      {dialog?.kind === "move" && (
        <MoveToProjectDialog session={dialog.session} finalFocus={dialogFocus} onClose={dismiss} />
      )}
      {dialog?.kind === "delete" && (
        <ConfirmDialog
          open={!dialog.closing}
          onDismiss={() => setDialog({ ...dialog, closing: true })}
          onOpenChangeComplete={(open) => {
            if (!open) dismiss();
          }}
          finalFocus={dialogFocus}
          title={t("session.delete.title")}
          body={t("session.delete.body", { title: sessionDisplayTitle(t, dialog.session.title) })}
          confirmLabel={t("session.action.delete")}
          cancelLabel={t("common.cancel")}
          destructive
          onConfirm={() => {
            if (dialog.closing) return;
            dismiss();
            void remove(dialog.session);
          }}
        />
      )}
    </>
  );
}
