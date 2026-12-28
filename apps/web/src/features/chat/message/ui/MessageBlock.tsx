import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion } from "motion/react";
import { type BlockCtx } from "@/features/chat/message/ui/BlockRenderer";
import { SteerInputStatus, type TranscriptRow } from "@/features/agent/public/conversation";
import { type TurnChange } from "@/features/chat/message/application/turnChanges";
import {
  memo,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { flushSync } from "react-dom";
import { Slot } from "@/extensions/host/Slot";
import {
  MessageActionsActive,
  MessageContext,
  useMessageContext,
} from "@/features/chat/public/messageContext";
import {
  messageActionsVisibility,
  messageDraftContent,
  type MessageActionsVisibility,
} from "@/features/chat/message-actions/public/messageActions";
import { useComposer } from "@/features/composer/public/composer";
import { messageActionMaterialization } from "@/features/chat/message/application/messageBlockModel";
import { clsx } from "clsx";
import { useT } from "@/lib/i18n/index";
import { stepEnter } from "@/lib/motion";
import { MESSAGE_CONTENT_CLASS } from "@/features/chat/message/ui/messageContent";
import { MessageContextMenu } from "@/features/chat/message/ui/MessageContextMenu";
import { MessageEditor } from "@/features/chat/message/ui/MessageEditor";
import { renderMessageBlocks } from "@/features/chat/message/ui/BlockRenderer";
import { isAttached, MessageAttachments } from "@/features/chat/message/ui/MessageAttachments";
import { APPROVAL_ITEMS } from "@/ui/agent/index";
import { type StandaloneToolResultFor } from "@/features/chat/public/tools/rendering";
import {
  MessageVisibleMaterialOwner,
  MessageVisibleMaterialProvider,
  useVisibleActionMaterialization,
} from "@/features/chat/message/ui/messageVisibleMaterial";
import { reveal } from "@/ui/index";
import { KEEPS_LINES, useStepResize } from "@/ui/atoms/use-step-resize";
import { Button, quoteSourceProps, Tooltip } from "@flame/ui";
import { corner, type as typeStep } from "@flame/ui/tokens.stylex";
import { messageStyles } from "@/features/chat/message/ui/messageStyles";
import { RootRunOutcome } from "@/features/chat/message/ui/RootRunOutcome";
import { RunRecovery } from "@/features/chat/message/ui/RunRecovery";
import { TurnChanges } from "@/features/chat/message/ui/TurnChanges";
import { transcriptSourceScope, TRANSCRIPT_MESSAGE_ITEM } from "@/ui/agent/transcript-source";

/** Opens a sent message for changes, and holds them until it is sent again or they are given up. */
function useMessageEdit(sessionId: string, { message, runOwner }: TranscriptRow) {
  const { messageDrafts } = useComposer();
  const kept = messageDrafts.useDraft(message.id);
  // On its way out again it shows what was sent. If that fails, its changes are here again.
  const draft = runOwner.kind === "owned" ? kept : null;
  const button = useRef<HTMLButtonElement>(null);
  const opened = useRef(false);
  const editing = draft !== null;
  useEffect(() => {
    opened.current = false;
  }, [editing]);
  const edit = useCallback(() => {
    opened.current = true;
    messageDrafts.begin(sessionId, message.id, messageDraftContent(message));
  }, [messageDrafts, sessionId, message]);
  const cancel = useCallback(() => {
    flushSync(() => messageDrafts.discard(message.id));
    button.current?.focus({ preventScroll: true });
  }, [messageDrafts, message.id]);
  // A message that scrolls back into view does not take the focus along.
  const startsSelected = useCallback(() => opened.current, []);
  return { draft, edit, cancel, startsSelected, button };
}

// Reclaim only the focus the stream took: a child that had focus and is now
// unmounted. One still in the DOM means the user blurred to body on purpose.
// Pointer focus has no keyboard position to keep, and a focused row would
// stop the transcript from following the stream.
function useStreamFocusReclaim(column: RefObject<HTMLDivElement | null>) {
  const lastFocused = useRef<{ element: Element; approval?: string } | null>(null);
  useEffect(() => {
    const node = column.current;
    const prior = lastFocused.current;
    if (!node || !prior) return;
    const doc = node.ownerDocument;
    if (doc.activeElement !== doc.body) return;
    lastFocused.current = null;
    if (prior.element.isConnected) return;
    // A reply can fold this tool into a group anchored to an earlier read.
    if (prior.approval)
      node
        .querySelector<HTMLElement>(`[${APPROVAL_ITEMS}~="${CSS.escape(prior.approval)}"]`)
        ?.focus({ preventScroll: true });
    if (doc.activeElement === doc.body) node.focus({ preventScroll: true });
  });
  function remember(event: FocusEvent<HTMLDivElement> | KeyboardEvent<HTMLDivElement>) {
    const element = event.target;
    if (!(element instanceof Element) || !element.matches(":focus-visible")) {
      lastFocused.current = null;
      return;
    }
    const owner = element.closest(`[${APPROVAL_ITEMS}]`);
    lastFocused.current = {
      element,
      approval:
        owner && event.currentTarget.contains(owner)
          ? owner.getAttribute(APPROVAL_ITEMS)?.split(" ", 1)[0]
          : undefined,
    };
  }
  return {
    onFocusCapture: remember,
    onKeyDownCapture: (event: KeyboardEvent<HTMLDivElement>) => {
      // Keyboard activation can make pointer focus visible without another focus event.
      if (event.key === "Enter" || event.key === " ") remember(event);
    },
    onBlurCapture: (event: FocusEvent<HTMLDivElement>) => {
      if (event.relatedTarget) lastFocused.current = null;
    },
  };
}

function MessageContentBody({ itemId, children }: { itemId?: string; children: ReactNode }) {
  return (
    <div
      {...{ [TRANSCRIPT_MESSAGE_ITEM]: itemId }}
      {...MESSAGE_QUOTE_SOURCE}
      {...KEEPS_LINES}
      className={clsx(
        MESSAGE_CONTENT_CLASS,
        stylex.props(messageStyles.body, typeStep.prose).className,
      )}
    >
      <AnimatePresence initial={false}>{children}</AnimatePresence>
    </div>
  );
}

/** What someone said, on the surface it is also changed on. */
function Prompt({ editor, body }: { editor?: ReactNode; body: ReactNode }) {
  const surface = useStepResize(editor ? "edit" : "read");
  if (!editor && !body) return null;
  return (
    <div
      ref={surface}
      data-user-message-bubble=""
      tabIndex={editor ? undefined : -1}
      data-reading-focus={editor ? "group" : "passage"}
      {...stylex.props(messageStyles.bubble, corner.bubble, !!editor && messageStyles.bubbleOpen)}
    >
      {editor ?? body}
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
  const [pointed, setPointed] = useState(false);
  const [focused, setFocused] = useState(false);
  const pinned = visibility === "pinned";
  return (
    <div
      data-slot={pinned ? "latest-reply-actions" : undefined}
      data-reveal={visibility === "hover" ? "hover" : undefined}
      onPointerEnter={() => setPointed(true)}
      onPointerLeave={() => setPointed(false)}
      onFocus={() => setFocused(true)}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setFocused(false);
      }}
      {...stylex.props(
        messageStyles.actions,
        ACTIONS_VISIBILITY[visibility],
        user ? messageStyles.actionsPrompt : messageStyles.actionsOutdentStart,
      )}
    >
      <Tooltip.Provider>
        <MessageActionsActive value={pinned || pointed || focused}>
          <Slot name="message.actions" />
        </MessageActionsActive>
      </Tooltip.Provider>
    </div>
  );
}

function AddToDraft() {
  const { sessionId, message } = useMessageContext();
  const t = useT();
  const composer = useComposer();
  const held = composer.useSendHeld();
  const loading = composer.useDraftLoading();
  const input = messageDraftContent(message);
  if (!input.length) return null;

  return (
    <Button
      size="sm"
      variant="outline"
      disabled={held || loading}
      onClick={() => {
        if (composer.captureDraftRecovery(sessionId)(input)) composer.focus();
      }}
    >
      {t("agent.steer.addToDraft")}
    </Button>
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
  changes?: readonly TurnChange[];
  answerFollows?: boolean;
}) {
  const msg = row.message;
  const isUser = msg.role === "user";
  const t = useT();
  const columnRef = useRef<HTMLDivElement>(null);
  const [retainedActivity, setRetainedActivity] = useState<ReadonlySet<string>>(() => new Set());
  const { draft: edited, edit, cancel, startsSelected, button } = useMessageEdit(sessionId, row);
  const messageContext = useMemo(
    () => ({ sessionId, message: msg, runActive: isRunning, edit, editButton: button }),
    [sessionId, msg, isRunning, edit, button],
  );

  const [visibleMaterialOwner] = useState(() => new MessageVisibleMaterialOwner());
  const acceptedActionMaterialization = messageActionMaterialization(row);
  const actionMaterialization = useVisibleActionMaterialization(
    visibleMaterialOwner,
    acceptedActionMaterialization,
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
  const outcome = terminalRun && msg.runId && (
    <RootRunOutcome
      runId={msg.runId}
      outcome={terminalRun.outcome}
      actions={
        isLast &&
        !isRunning &&
        ctx.childRunId === undefined && (
          <RunRecovery sessionId={sessionId} runId={msg.runId} run={terminalRun} />
        )
      }
    />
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
        {outcome}
      </MessageContext.Provider>
    );
  }

  const userRole = ctx.childRunId === undefined ? "role.user" : "role.task";
  const roleLabel = t(isUser ? userRole : "role.assistant");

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
  if (content.length === 0 && attached.length === 0 && !edited)
    return (
      <>
        {changed}
        {outcome}
      </>
    );

  const body = content.length > 0 && (
    <MessageContentBody itemId={isUser && msg.runId ? msg.id : undefined}>
      {content}
    </MessageContentBody>
  );
  const actions = actionsVisibility !== "absent" && !edited && (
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
          <div
            {...stylex.props(reveal.host, messageStyles.prompt, edited && messageStyles.promptOpen)}
          >
            <div {...stylex.props(messageStyles.promptContent)}>
              {attached.length > 0 && !edited && (
                <MessageAttachments items={attached} pictures="small" align="end" />
              )}
              <Prompt
                body={body}
                editor={
                  edited && (
                    <MessageEditor
                      message={msg}
                      edit={edited}
                      startsSelected={startsSelected}
                      onCancel={cancel}
                    />
                  )
                }
              />
            </div>
            {actions}
          </div>
          <SteerInputStatus
            feedback={row.inputFeedback}
            messageId={msg.id}
            reason={msg.steer?.reason}
            notAppliedAction={ctx.childRunId === undefined ? <AddToDraft /> : undefined}
          />
        </>
      ) : (
        <>
          {body}
          {changed}
          {outcome}
          {actions}
        </>
      )}
    </div>
  );

  return (
    <MessageContext.Provider value={messageContext}>
      <MessageVisibleMaterialProvider
        owner={visibleMaterialOwner}
        source={acceptedActionMaterialization}
      >
        <MessageContextMenu msg={msg} label={roleLabel} disabled={!closesReply || edited !== null}>
          {messageColumn}
        </MessageContextMenu>
        {isUser && outcome && (
          <div
            {...stylex.props(
              messageStyles.unanswered,
              messageStyles.replaceable,
              edited && messageStyles.replaced,
            )}
          >
            {outcome}
          </div>
        )}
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
