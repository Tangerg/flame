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
  MenuActions,
  type MenuAction,
  type MenuActionsProps,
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
import { SESSION_ACTION, type SessionActionSpec } from "./sessionActions";
import { SessionActionDialog } from "@/features/navigation/ui/SessionActionDialog";
import { SessionForkDialog } from "@/features/navigation/ui/SessionForkDialog";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { writeToClipboard } from "@/lib/clipboard";
import { useLocale, useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { iconGlyph } from "@/ui/icons/index";

type SessionTarget = CapturedSession &
  SessionListEntry &
  ObservedSession & {
    preferences: AgentSessionSummary["preferences"];
    workspace: AgentSessionSummary["workspace"];
    lastRootId?: string;
  };

type PendingDialog =
  | { kind: "contributed"; action: SessionActionSpec; session: CapturedSession }
  | { kind: "fork"; session: SessionTarget }
  | { kind: "delete"; session: SessionTarget; name: string };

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
  const actions: MenuActionsProps["items"] = [
    {
      id: "pin",
      icon: iconGlyph(favorite ? "pin-off" : "pin"),
      disabled: !available,
      label: t(favorite ? "session.action.unpin" : "session.action.pin"),
      onClick: () => void toggleFavorite(session),
    },
    ...contributedActions.map((action): MenuAction => ({
      id: action.id,
      icon: iconGlyph("edit"),
      disabled: !available,
      label: localizedText(action.title, action.localizedTitles, locale),
      onAfterClose: () =>
        setDialog({
          kind: "contributed",
          action,
          session: Object.freeze({ id, historyId: session.historyId, version, title: rawTitle }),
        }),
    })),
    {
      id: "fork",
      icon: iconGlyph("fork"),
      disabled: !available,
      label: t("session.action.fork"),
      onAfterClose: () => setDialog({ kind: "fork", session }),
    },
    {
      id: "visibility",
      icon: iconGlyph(hidden ? "eye" : "eye-off"),
      label: t(hidden ? "session.action.showInLists" : "session.action.hideFromLists"),
      disabled: !available || session.status !== "idle",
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
    },
    {
      id: "copy",
      icon: iconGlyph("copy"),
      label: t("common.copy"),
      items: [
        !!workspacePath && {
          id: "cwd",
          icon: iconGlyph("folder"),
          label: t("session.identity.copyCwd"),
          onClick: () =>
            void writeToClipboard(messages.show, workspacePath, {
              successLabel: t("session.identity.copiedCwd"),
            }),
        },
        {
          id: "id",
          icon: iconGlyph("copy"),
          label: t("session.identity.copyId"),
          onClick: () =>
            void writeToClipboard(messages.show, id, {
              successLabel: t("session.identity.copiedId"),
            }),
        },
      ],
    },
  ];

  const menuItems = (
    <>
      <MenuActions items={actions} />
      <Separator />
      <MenuActions
        items={[
          {
            id: "delete",
            icon: iconGlyph("trash"),
            label: t("session.action.delete"),
            disabled: !available,
            variant: "danger",
            onAfterClose: () => setDialog({ kind: "delete", session, name: title }),
          },
        ]}
      />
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
        <Dropdown.Menu>{menuItems}</Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );

  return (
    <ContextMenu>
      <ContextMenu.Trigger render={renderTarget(more)} />
      <ContextMenu.Popover aria-label={title}>
        <ContextMenu.Menu>{menuItems}</ContextMenu.Menu>
      </ContextMenu.Popover>
    </ContextMenu>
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
