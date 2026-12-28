import { localizedText, type CapturedSession } from "@flame/component-sdk";
import {
  createContext,
  type ReactElement,
  type ReactNode,
  type RefObject,
  useCallback,
  useContext,
  useRef,
  useState,
} from "react";
import * as stylex from "@stylexjs/stylex";
import {
  useContentVisible,
  Button,
  ConfirmDialog,
  ContextMenu,
  DialogPresence,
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
  type AgentSessionSummary,
} from "@/features/agent/public/session";
import type { ObservedSession } from "@/features/agent/public/sessionView";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import {
  SESSION_ACTION,
  type SessionActionSpec,
} from "@/features/navigation/public/sessionActions";
import { SessionActionDialog } from "@/features/navigation/ui/SessionActionDialog";
import { SessionForkDialog } from "@/features/navigation/ui/SessionForkDialog";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { writeToClipboard } from "@/lib/clipboard";
import { useLocale, useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { type IconName } from "@/ui/icons/index";

type SessionTarget = CapturedSession &
  SessionListEntry &
  ObservedSession & {
    preferences: AgentSessionSummary["preferences"];
    workspace: AgentSessionSummary["workspace"];
    lastRootId?: string;
  };

type MenuAction = {
  id: string;
  icon: IconName;
  label: string;
  disabled?: boolean;
} & ({ onClick(): void } | { onAfterClose(): void });

type PendingDialog =
  | { kind: "contributed"; action: SessionActionSpec; session: CapturedSession }
  | { kind: "fork"; session: SessionTarget }
  | { kind: "delete"; session: SessionTarget; name: string };

function ActionItems({
  Menu,
  actions,
  disabled,
}: {
  Menu: typeof ContextMenu | typeof Dropdown;
  actions: readonly MenuAction[];
  disabled?: boolean;
}) {
  return actions.map(({ id, icon, label, disabled: unavailable, ...activate }) => (
    <Menu.Item key={id} textValue={label} disabled={disabled || unavailable} {...activate}>
      <Icon name={icon} />
      <Label>{label}</Label>
    </Menu.Item>
  ));
}

export function SessionActionsMenu({
  session,
  displayName,
  renderTarget,
  renderTrigger,
  finalFocus,
}: {
  session: SessionTarget;
  displayName?: string;
  renderTarget: (more: ReactElement) => ReactElement;
  renderTrigger?: (ref: RefObject<HTMLButtonElement | null>, label: string) => ReactElement;
  finalFocus?: RefObject<HTMLElement | null>;
}) {
  const t = useT();
  const locale = useLocale();
  const open = useContext(DialogOwner);
  if (!open) throw new Error("SessionDialogHost is required");
  const available = useRuntimeCommandsAvailable();
  const { messages } = useNotifications();
  const contributedActions = useExtensionPoint(SESSION_ACTION);
  const hidden = isSessionHidden(session, useHiddenSessions());
  const setSessionHidden = useSetSessionHidden();
  const toggleFavorite = useToggleFavorite();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const setDialog = (request: PendingDialog) => {
    const origin = (finalFocus ?? triggerRef).current;
    if (origin) open({ ...request, origin });
  };
  const {
    id,
    version,
    title: rawTitle,
    workspace: { path: workspacePath },
    preferences: { favorite },
  } = session;
  const title = displayName ?? sessionDisplayTitle(t, rawTitle);
  const actions: MenuAction[] = [
    {
      id: "pin",
      icon: favorite ? "pin-off" : "pin",
      label: t(favorite ? "session.action.unpin" : "session.action.pin"),
      onClick: () => void toggleFavorite(session),
    },
    ...contributedActions.map((action): MenuAction => ({
      id: action.id,
      icon: "edit",
      label: localizedText(action.title, action.localizedTitles, locale),
      onAfterClose: () =>
        setDialog({
          kind: "contributed",
          action,
          session: Object.freeze({ id, historyId: session.historyId, version, title: rawTitle }),
        }),
    })),
  ];
  actions.push({
    id: "fork",
    icon: "fork",
    label: t("session.action.fork"),
    onAfterClose: () => setDialog({ kind: "fork", session }),
  });
  actions.push({
    id: "visibility",
    icon: hidden ? "eye" : "eye-off",
    label: t(hidden ? "session.action.showInLists" : "session.action.hideFromLists"),
    disabled: session.status !== "idle",
    onClick: () => {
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
      onClick: () =>
        void writeToClipboard(messages.show, workspacePath, {
          successLabel: t("session.identity.copiedCwd"),
        }),
    });
  }
  copies.push({
    id: "id",
    icon: "copy",
    label: t("session.identity.copyId"),
    onClick: () =>
      void writeToClipboard(messages.show, id, {
        successLabel: t("session.identity.copiedId"),
      }),
  });

  const menuItems = (Menu: typeof ContextMenu | typeof Dropdown) => (
    <>
      <ActionItems Menu={Menu} actions={actions} disabled={!available} />
      <Separator />
      <Menu.SubmenuTrigger>
        <Menu.Item textValue={t("common.copy")}>
          <Icon name="copy" />
          <Label>{t("common.copy")}</Label>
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
        onAfterClose={() => setDialog({ kind: "delete", session, name: title })}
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
    </>
  );
}

type DialogRequest = PendingDialog & { origin: HTMLElement };
const DialogOwner = createContext<((dialog: DialogRequest) => void) | null>(null);

export function SessionDialogHost({
  children,
  covered,
  returnFocus,
}: {
  children: ReactNode;
  covered?: boolean;
  returnFocus?(origin: HTMLElement, sessionId: string): HTMLElement | false;
}) {
  const t = useT();
  const remove = useDeleteSession();
  const visible = useContentVisible();
  const [dialog, setDialog] = useState<DialogRequest>();
  if ((!visible || covered) && dialog) setDialog(undefined);

  const dismiss = useCallback(
    () => setDialog((current) => (current === dialog ? undefined : current)),
    [dialog],
  );
  const finalFocus = () =>
    dialog ? (returnFocus?.(dialog.origin, dialog.session.id) ?? dialog.origin) : false;

  return (
    <DialogOwner value={setDialog}>
      {children}
      <DialogPresence>
        {dialog?.kind === "contributed" && (
          <SessionActionDialog
            action={dialog.action}
            session={dialog.session}
            finalFocus={finalFocus}
            close={dismiss}
          />
        )}
      </DialogPresence>
      {dialog?.kind === "fork" && (
        <SessionForkDialog session={dialog.session} finalFocus={finalFocus} close={dismiss} />
      )}
      <DialogPresence>
        {dialog?.kind === "delete" && (
          <ConfirmDialog
            open
            title={t("session.delete.title")}
            description={t("session.delete.body", { title: dialog.name })}
            confirmLabel={t("session.action.delete")}
            cancelLabel={t("common.cancel")}
            destructive
            finalFocus={finalFocus}
            onConfirm={() => {
              dismiss();
              void remove(dialog.session);
            }}
            onCancel={dismiss}
          />
        )}
      </DialogPresence>
    </DialogOwner>
  );
}
