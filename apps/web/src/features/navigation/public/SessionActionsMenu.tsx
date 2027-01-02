import { localizedText, type CapturedSession } from "@flame/component-sdk";
import {
  createContext,
  type ReactElement,
  type ReactNode,
  type RefObject,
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
  useFocusReturn,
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
import { iconGlyph, Icon } from "@/ui/icons/index";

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
  trigger,
  finalFocus,
}: {
  session: SessionTarget;
  displayName?: string;
  renderTarget: (more: ReactElement) => ReactElement;
  /** Opens the menu in place of the three dots, and gets its name. */
  trigger?: ReactElement;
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
        if (!setSessionHidden(session, !hidden) || hidden) return;
        messages.show({ level: "success", message: t("session.hidden.notice") });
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
      <Dropdown.Separator />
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
  const more = (
    <Dropdown>
      <Dropdown.Trigger ref={triggerRef} aria-label={t("session.row.more", { title })}>
        {trigger ?? (
          <Button
            data-focus-inset=""
            {...stylex.props(vocab.hold)}
            variant="ghost"
            isIconOnly
            size="sm"
          >
            <Icon name="more" size="sm" />
          </Button>
        )}
      </Dropdown.Trigger>
      <Dropdown.Popover aria-label={title}>
        <Dropdown.Menu>{menuItems}</Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );

  return (
    <ContextMenu>
      <ContextMenu.Trigger>{renderTarget(more)}</ContextMenu.Trigger>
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
  /** Where the focus goes instead of the control that opened the dialog. */
  returnFocus?(origin: HTMLElement, sessionId: string): HTMLElement | null | undefined;
}) {
  const t = useT();
  const remove = useDeleteSession();
  const visible = useContentVisible();
  const { openedFrom, finalFocus: returnToOrigin } = useFocusReturn();
  const [dialog, setDialog] = useState<DialogRequest>();
  if ((!visible || covered) && dialog) setDialog(undefined);

  const open = (request: DialogRequest) => {
    openedFrom(request.origin);
    setDialog(request);
  };
  const dismiss = () => setDialog((current) => (current === dialog ? undefined : current));
  const finalFocus = () =>
    (dialog && returnFocus?.(dialog.origin, dialog.session.id)) ?? returnToOrigin();

  return (
    <DialogOwner value={open}>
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
