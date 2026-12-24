import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion } from "motion/react";
import { type BlockCtx } from "@/features/chat/message/ui/BlockRenderer";
import { SteerInputStatus, type TranscriptRow } from "@/features/agent/public/conversation";
import { type FileChange } from "@/features/agent/public/messagePresentation";
import { messageRowKey } from "@/features/agent/public/sessionView";
import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type FocusEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { Slot } from "@/extensions/host/Slot";
import { MessageContext } from "@/features/chat/public/messageContext";
import {
  canEditMessage,
  editMessageInComposer,
  messageActionsVisibility,
  type HistoryEditScope,
  type MessageActionsVisibility,
} from "@/features/chat/message-actions/public/messageActions";
import { useComposer } from "@/features/composer/public/composer";
import { useNotifications } from "@/features/notifications/public/notifier";
import { messageActionMaterialization } from "@/features/chat/message/application/messageBlockModel";
import { BLOCK_ANCHOR_ATTR } from "@/features/chat/message/application/renderUnitAnchor";
import { clsx } from "clsx";
import { useT, type MessageKey } from "@/lib/i18n/index";
import { stepEnter } from "@/lib/motion";
import { MESSAGE_CONTENT_CLASS } from "@/features/chat/message/ui/messageContent";
import { MessageContextMenu } from "@/features/chat/message/ui/MessageContextMenu";
import { renderMessageBlocks } from "@/features/chat/message/ui/BlockRenderer";
import { isAttached, MessageAttachments } from "@/features/chat/message/ui/MessageAttachments";
import {
  closestDelegatedRun,
  delegatedRunOpener,
} from "@/features/chat/message/ui/DelegatedRunLink";
import { SETTLED_APPROVAL_SLOT } from "@/ui/agent/index";
import { type StandaloneToolResultFor } from "@/features/chat/public/tools/rendering";
import {
  MessageVisibleMaterialOwner,
  MessageVisibleMaterialProvider,
  useVisibleActionMaterialization,
} from "@/features/chat/message/ui/messageVisibleMaterial";
import { reveal, useContentVisible } from "@/ui/index";
import { ConfirmDialog, quoteSourceProps, Tooltip } from "@flame/ui";
import { corner, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles } from "@/features/chat/message/ui/messageStyles";
import { RootRunOutcome } from "@/features/chat/message/ui/RootRunOutcome";
import { TurnChanges } from "@/features/chat/message/ui/TurnChanges";
import { transcriptSourceScope, TRANSCRIPT_MESSAGE_ITEM } from "@/ui/agent/transcript-source";

type DraftReplacementScope = "draft" | HistoryEditScope;

const draftReplacementCopy = {
  draft: { body: "msgActions.replaceDraft.body", confirm: "msgActions.replaceDraft.confirm" },
  history: {
    body: "msgActions.replaceDraft.historyBody",
    confirm: "msgActions.replaceDraft.historyConfirm",
  },
  historyAndFiles: {
    body: "msgActions.replaceDraft.historyFilesBody",
    confirm: "msgActions.replaceDraft.historyFilesConfirm",
  },
} satisfies Record<DraftReplacementScope, { body: MessageKey; confirm: MessageKey }>;

interface DraftReplacement {
  status: "confirming" | "dismissed" | "confirmed" | "ready";
  scope: DraftReplacementScope;
  origin: HTMLElement | null;
  apply: () => boolean;
}

// A replacement is confirmed in a dialog and applied only after the dialog and
// its focus manager are gone, so the Composer can take focus cleanly.
function useDraftReplacement(column: RefObject<HTMLDivElement | null>) {
  const t = useT();
  const { messages } = useNotifications();
  const visible = useContentVisible();
  const [replacement, setReplacement] = useState<DraftReplacement | null>(null);
  useLayoutEffect(() => {
    if (replacement?.status !== "ready") return;
    setReplacement(null);
    if (replacement.apply()) return;
    const origin = replacement.origin?.isConnected ? replacement.origin : column.current;
    if (visible && origin && origin.ownerDocument.activeElement === origin.ownerDocument.body)
      origin.focus({ preventScroll: true });
    messages.notify("info", t("msgActions.replaceDraft.changed"), { source: "composer" });
  }, [replacement, messages, t, visible, column]);
  const confirm = useCallback(
    (scope: DraftReplacementScope, apply: () => boolean, origin?: HTMLElement) => {
      setReplacement({ status: "confirming", scope, origin: origin ?? column.current, apply });
    },
    [column],
  );
  return { replacement, setReplacement, confirm, visible };
}

function DraftReplacementDialog({
  replacement,
  visible,
  column,
  onChange,
}: {
  replacement: DraftReplacement;
  visible: boolean;
  column: RefObject<HTMLDivElement | null>;
  onChange: (next: DraftReplacement | null) => void;
}) {
  const t = useT();
  const copy = draftReplacementCopy[replacement.scope];
  return (
    <ConfirmDialog
      open={visible && replacement.status === "confirming"}
      onCancel={() => {
        if (replacement.status === "confirming") onChange({ ...replacement, status: "dismissed" });
      }}
      onOpenChangeComplete={(open) => {
        if (open) return;
        onChange(replacement.status === "confirmed" ? { ...replacement, status: "ready" } : null);
      }}
      title={t("msgActions.replaceDraft.title")}
      description={t(copy.body)}
      confirmLabel={t(copy.confirm)}
      cancelLabel={t("common.cancel")}
      destructive
      finalFocus={
        replacement.status === "confirmed"
          ? false
          : () => (replacement.origin?.isConnected ? replacement.origin : (column.current ?? false))
      }
      onConfirm={() => onChange({ ...replacement, status: "confirmed" })}
    />
  );
}

// Reclaim only the focus the stream took: a child that had focus and is now
// unmounted. One still in the DOM means the user blurred to body on purpose.
// Pointer focus has no keyboard position to keep, and a focused row would
// stop the transcript from following the stream.
function useStreamFocusReclaim(column: RefObject<HTMLDivElement | null>) {
  const lastFocused = useRef<{ element: Element; block: Element | null; runId?: string } | null>(
    null,
  );
  useEffect(() => {
    const node = column.current;
    const prior = lastFocused.current;
    if (!node || !prior) return;
    const doc = node.ownerDocument;
    if (doc.activeElement !== doc.body) return;
    lastFocused.current = null;
    if (prior.element.isConnected) return;
    if (prior.runId) delegatedRunOpener(node, prior.runId)?.focus({ preventScroll: true });
    if (doc.activeElement === doc.body && prior.block && node.contains(prior.block))
      prior.block
        .querySelector<HTMLElement>(`[data-slot="${SETTLED_APPROVAL_SLOT}"]`)
        ?.focus({ preventScroll: true });
    if (doc.activeElement === doc.body) node.focus({ preventScroll: true });
  });
  return {
    onFocusCapture: (event: FocusEvent<HTMLDivElement>) => {
      const element = event.target;
      if (!element.matches(":focus-visible")) {
        lastFocused.current = null;
        return;
      }
      const block = element.closest(`[${BLOCK_ANCHOR_ATTR}]`);
      lastFocused.current = {
        element,
        block: event.currentTarget.contains(block) ? block : null,
        runId: closestDelegatedRun(element)?.runId,
      };
    },
    onBlurCapture: (event: FocusEvent<HTMLDivElement>) => {
      if (event.relatedTarget) lastFocused.current = null;
    },
  };
}

function MessageContentBody({
  user,
  itemId,
  children,
}: {
  user: boolean;
  itemId?: string;
  children: ReactNode;
}) {
  return (
    <div
      data-user-message-bubble={user ? "" : undefined}
      {...{ [TRANSCRIPT_MESSAGE_ITEM]: itemId }}
      {...MESSAGE_QUOTE_SOURCE}
      className={clsx(
        MESSAGE_CONTENT_CLASS,
        stylex.props(
          messageStyles.body,
          typeStep.prose,
          user && messageStyles.bubble,
          user && corner.bubble,
        ).className,
      )}
    >
      <AnimatePresence initial={false}>{children}</AnimatePresence>
    </div>
  );
}

function MessageActionsRow({
  visibility,
  user,
}: {
  visibility: Exclude<MessageActionsVisibility, "absent">;
  user: boolean;
}) {
  return (
    <div
      data-slot={visibility === "pinned" ? "latest-reply-actions" : undefined}
      data-reveal={visibility === "hover" ? "hover" : undefined}
      {...stylex.props(
        messageStyles.actions,
        ACTIONS_VISIBILITY[visibility],
        user ? messageStyles.actionsPrompt : messageStyles.actionsOutdentStart,
      )}
    >
      <Tooltip.Provider>
        <Slot name="message.actions" />
      </Tooltip.Provider>
    </div>
  );
}

function MessageBlockInner({
  row,
  ctx,
  sessionId,
  isLast,
  isRunning,
  standaloneToolResult,
  changes,
  answerFollows = false,
}: {
  row: TranscriptRow;
  ctx: BlockCtx;
  sessionId: string;
  isLast: boolean;
  isRunning: boolean;
  standaloneToolResult: StandaloneToolResultFor;
  changes?: readonly FileChange[];
  answerFollows?: boolean;
}) {
  const msg = row.message;
  const isUser = msg.role === "user";
  const t = useT();
  const composer = useComposer();
  const columnRef = useRef<HTMLDivElement>(null);
  const [retainedActivity, setRetainedActivity] = useState<ReadonlySet<string>>(() => new Set());
  const {
    replacement: draftReplacement,
    setReplacement: setDraftReplacement,
    confirm: confirmDraftReplacement,
    visible,
  } = useDraftReplacement(columnRef);
  const editInComposer = useCallback(
    (origin?: HTMLElement) => {
      editMessageInComposer(composer, msg, (apply) =>
        confirmDraftReplacement("draft", apply, origin),
      );
    },
    [composer, msg, confirmDraftReplacement],
  );
  const messageContext = useMemo(
    () => ({
      sessionId,
      message: msg,
      runActive: isRunning,
      editInComposer,
      confirmHistoryEdit: confirmDraftReplacement,
    }),
    [sessionId, msg, isRunning, editInComposer, confirmDraftReplacement],
  );

  const rowKey = messageRowKey(msg);
  const visibleMaterialOwner = useMemo(
    () => new MessageVisibleMaterialOwner(sessionId, rowKey),
    [rowKey, sessionId],
  );
  const acceptedActionMaterialization = messageActionMaterialization(row);
  const visibleMaterialGeneration =
    acceptedActionMaterialization === "active" ? visibleMaterialOwner : row;
  const actionMaterialization = useVisibleActionMaterialization(
    visibleMaterialOwner,
    acceptedActionMaterialization,
    visibleMaterialGeneration,
  );
  const terminalRun = row.terminalRun;
  // A Run stopped or failed before its answer ends on commentary, which then needs the reply actions.
  const closesReply = msg.phase !== "commentary" || terminalRun !== undefined;
  const actionsVisibility = closesReply
    ? messageActionsVisibility({
        materialization: actionMaterialization,
        latestReply: !isUser && isLast && !isRunning,
      })
    : "absent";

  const focusReclaim = useStreamFocusReclaim(columnRef);
  const submittedMessage = terminalRun?.submittedMessage;
  const footer = (
    <>
      {terminalRun && msg.runId && (
        <RootRunOutcome
          runId={msg.runId}
          outcome={terminalRun.outcome}
          recovery={
            submittedMessage && canEditMessage(submittedMessage)
              ? {
                  message: submittedMessage,
                  restore: (origin) =>
                    editMessageInComposer(composer, submittedMessage, (apply) =>
                      confirmDraftReplacement("draft", apply, origin),
                    ),
                }
              : undefined
          }
        />
      )}
      {draftReplacement && draftReplacement.status !== "ready" && (
        <DraftReplacementDialog
          replacement={draftReplacement}
          visible={visible}
          column={columnRef}
          onChange={setDraftReplacement}
        />
      )}
    </>
  );

  const content = renderMessageBlocks(row, ctx, standaloneToolResult, answerFollows, {
    retainedActivity,
    retainActivity(anchor) {
      setRetainedActivity((current) =>
        current.has(anchor) ? current : new Set(current).add(anchor),
      );
    },
  });

  if (msg.role === "system") {
    return (
      <MessageContext.Provider value={messageContext}>
        <div className={MESSAGE_CONTENT_CLASS}>{content}</div>
        {footer}
      </MessageContext.Provider>
    );
  }

  const roleLabel = t(isUser ? "role.user" : "role.assistant");

  const changed = (
    <AnimatePresence initial={false}>
      {changes && (
        <motion.div key="changes" {...stepEnter} {...stylex.props(messageStyles.changes)}>
          <TurnChanges changes={changes} sessionId={sessionId} />
        </motion.div>
      )}
    </AnimatePresence>
  );
  const attached = isUser
    ? msg.blocks.flatMap((block, index) =>
        isAttached(block) ? [{ id: String(index), block }] : [],
      )
    : [];
  if (content.length === 0 && attached.length === 0)
    return (
      <>
        {changed}
        {footer}
      </>
    );

  const body = content.length > 0 && (
    <MessageContentBody user={isUser} itemId={isUser && msg.runId ? msg.id : undefined}>
      {content}
    </MessageContentBody>
  );
  const actions = actionsVisibility !== "absent" && (
    <MessageActionsRow visibility={actionsVisibility} user={isUser} />
  );
  const messageColumn = (
    <div
      ref={columnRef}
      tabIndex={-1}
      data-transcript-message-id={msg.id}
      {...transcriptSourceScope(sessionId, ctx.childRunId)}
      {...focusReclaim}
      {...stylex.props(
        !isUser && reveal.host,
        messageStyles.column,
        isUser && messageStyles.columnUser,
      )}
    >
      <h2 className={clsx("sr-only", stylex.props(messageStyles.unselectable).className)}>
        {roleLabel}
      </h2>
      {isUser ? (
        <>
          <div {...stylex.props(reveal.host, messageStyles.prompt)}>
            <div {...stylex.props(messageStyles.promptContent)}>
              {attached.length > 0 && (
                <MessageAttachments items={attached} pictures="small" align="end" />
              )}
              {body}
            </div>
            {actions}
          </div>
          <SteerInputStatus
            feedback={row.inputFeedback}
            messageId={msg.id}
            reason={msg.steer?.reason}
          />
        </>
      ) : (
        <>
          {body}
          {changed}
          {actions}
        </>
      )}
    </div>
  );

  return (
    <MessageContext.Provider value={messageContext}>
      <MessageVisibleMaterialProvider
        owner={visibleMaterialOwner}
        generation={visibleMaterialGeneration}
      >
        <MessageContextMenu msg={msg} label={roleLabel} disabled={!closesReply}>
          {messageColumn}
        </MessageContextMenu>
        {footer}
      </MessageVisibleMaterialProvider>
    </MessageContext.Provider>
  );
}

export const MessageBlock = memo(MessageBlockInner);

const MESSAGE_QUOTE_SOURCE = quoteSourceProps({ kind: "message" });

const ACTIONS_VISIBILITY = {
  hover: reveal.shown,
  pinned: messageStyles.actionsPinned,
} as const satisfies Record<Exclude<MessageActionsVisibility, "absent">, unknown>;
