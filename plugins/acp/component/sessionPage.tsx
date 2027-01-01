import { useRef, useState, type ReactNode, type RefObject } from "react";
import {
  CommandStatus,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Brain, Copy, Message, Plug, Stop } from "@flame/icons/react";
import {
  CopyMenu,
  ActivityLine,
  Announcement,
  Button,
  Conversation,
  EmptyState,
  Form,
  MessageField,
  MoreMenu,
  Notice,
  PanelCenter,
  RecordActions,
  RecordMeta,
  SegmentedControl,
  Transcript,
  TranscriptLoading,
  useReviewView,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import { isSettled } from "./activity";
import { FolderChanges } from "./folderChanges";
import { METHODS } from "./methods";
import type { Operations, Turn } from "./operations";
import { PermissionCard, questionOf } from "./permissionCard";
import { refusalCode, refusalRemedy, refusalText } from "./refusals";
import { folderName } from "./sessions";
import { isActivity, partOf, TranscriptEntry } from "./transcript";
import { useCommand } from "./useCommand";
import type { MessageDraft } from "./useMessages";
import type { Entry, Talk, TalkReading } from "./useTalk";

const PARTS = ["talk", "changes"] as const;
type Part = (typeof PARTS)[number];

const keyOf = ({ place }: Entry) => String(place);

/** How the last turn ended, unless it simply did. */
function TurnEnd({
  turn: { status, stopReason },
  agent,
  onReconnect,
  t,
}: {
  turn: Turn;
  agent: string;
  /** Absent while there is a connection. */
  onReconnect: (() => void) | undefined;
  t: Translate;
}) {
  if (status === "unconfirmed") {
    return (
      <Notice
        status="warning"
        action={onReconnect && { label: t("reconnect"), onClick: onReconnect }}
      >
        {t("turn.unconfirmed", { agent })}
      </Notice>
    );
  }
  switch (stopReason) {
    case "cancelled":
      return <ActivityLine icon={Stop} label={t("turn.stopped")} />;
    case "max_tokens":
    case "max_turn_requests":
    case "refusal":
      return (
        <Notice status="warning">{t(`turn.${stopReason}`, { agent })}</Notice>
      );
    default:
      return null;
  }
}

function Actions({
  talk: { nativeId, connected },
  part,
  onPart,
  reconnect,
  t,
}: {
  talk: Talk;
  part: Part;
  onPart(part: Part): void;
  reconnect: { onClick(): void; disabled: boolean };
  t: Translate;
}) {
  return (
    <RecordActions>
      <SegmentedControl
        size="sm"
        aria-label={t("part.label")}
        value={part}
        onValueChange={onPart}
        options={PARTS.map((value) => ({ value, label: t(`part.${value}`) }))}
      />
      <MoreMenu label={t("more")}>
        {!connected && (
          <MoreMenu.Item icon={Plug} label={t("reconnect")} {...reconnect} />
        )}
        <CopyMenu.Item icon={Copy} label={t("copyId")} material={nativeId} />
      </MoreMenu>
    </RecordActions>
  );
}

/** What a session is known by, as far as that is not what the reader has anyway. */
function Heading({
  talk: { workspaceId, cwd, entries },
  here,
  agent,
  t,
}: {
  talk: Talk;
  here: string | undefined;
  agent: string | undefined;
  t: Translate;
}) {
  const known = [agent, workspaceId !== here && cwd]
    .filter(Boolean)
    .join(" · ");
  // Places leave no gap, so a later start tells that the first ones are gone.
  const isCut = (entries[0]?.place ?? 1) > 1;
  if (!known && !isCut) return null;
  return (
    <RecordMeta>
      {known && <span>{known}</span>}
      {isCut && <span>{t("talk.start")}</span>}
    </RecordMeta>
  );
}

/** A session on its way in, one that could not be read, or one with no history. */
function Unsaid({
  context,
  reading: { value, error, loading, reload },
  agent,
  isStarting,
  t,
}: {
  context: WorkbenchContext;
  reading: TalkReading;
  agent: string;
  isStarting: boolean;
  t: Translate;
}) {
  if (value) {
    return (
      <PanelCenter>
        <EmptyState
          icon={Message}
          title={t(isStarting ? "talk.starting" : "talk.ask", { agent })}
          sub={folderName(value.cwd)}
        />
      </PanelCenter>
    );
  }
  if (error === undefined) {
    return <TranscriptLoading label={t("common.loading")} />;
  }
  const isGone = refusalCode(error) === "session_unavailable";
  const way = refusalRemedy(context, t)(error) ?? {
    label: t("common.retry"),
    onClick: reload,
    isPending: loading,
  };
  return (
    <PanelCenter role="status">
      <EmptyState
        icon={Message}
        title={t(isGone ? "talk.gone" : "talk.failed")}
        sub={isGone ? undefined : refusalText(error, t, agent)}
        action={
          !isGone && (
            <Button
              variant="tertiary"
              size="sm"
              isPending={way.isPending}
              onClick={way.onClick}
            >
              {way.label}
            </Button>
          )
        }
      />
    </PanelCenter>
  );
}

/** What a session needs before its first message creates it. */
export interface Start {
  form: ReactNode;
  notice: ReactNode;
  isRunning: boolean;
  /** Another one may still be on its way. */
  isHeld: boolean;
  onStart(): void;
}

/** A session: what was said and done, what waits for an answer, and the next message. */
export function SessionPage({
  context,
  operations,
  id = "",
  start,
  reading,
  agent,
  isAgentShown,
  draft,
  field,
  t,
}: {
  context: WorkbenchContext;
  operations: Operations;
  /** Absent until the first message creates the session on this same page. */
  id: string | undefined;
  start: Start;
  reading: TalkReading;
  agent: string;
  /** Several agents are at work here, so a session says which one it has. */
  isAgentShown: boolean;
  /** The next message, as far as it is written. */
  draft: MessageDraft;
  field: RefObject<HTMLTextAreaElement | null>;
  t: Translate;
}) {
  const connect = useCommand(context, operations, METHODS.open, `open/${id}`);
  const prompt = useCommand(
    context,
    operations,
    METHODS.prompt,
    `prompt/${id}`,
  );
  const cancel = useCommand(
    context,
    operations,
    METHODS.cancel,
    `cancel/${id}`,
  );
  const answer = useCommand(
    context,
    operations,
    METHODS.permission,
    `permission/${id}`,
  );
  const [part, setPart] = useState<Part>("talk");
  const commands = [connect, prompt, cancel, answer];
  const report =
    commands.find((action) => action.unanswered) ??
    commands.find((action) => action.error !== undefined);
  const [isSending, setSending] = useState(false);
  const review = useReviewView();
  const takesFocus = useRef(false);

  const isNew = !id;
  const talk = reading.value;
  const { entries = [], permissions = [], turn, cwd = "" } = talk ?? {};
  const isRunning = turn?.status === "running";
  const isLost = turn?.status === "unconfirmed";
  const [request, ...others] = permissions;
  const asking =
    request && entries.find(({ tool }) => tool?.id === request.toolId)?.tool;
  const question = request && questionOf(request, asking, { cwd, agent, t });

  // A turn that ends in view is read out. One that had ended before is not.
  const [followed, setFollowed] = useState<string>();
  if (isRunning && followed !== turn.id) setFollowed(turn.id);
  const hasFinished = turn?.status === "finished" && followed === turn.id;

  const say = (after: Turn | undefined) =>
    void prompt.send(
      {
        id,
        text: draft.text,
        ...(after && { previousTurn: after.id }),
        ...(after?.status === "unconfirmed" && { continue: true }),
      },
      () => draft.confirmed(),
      draft.waiting,
    );

  function send() {
    setSending(true);
    setPart("talk");
    if (isNew) {
      start.onStart();
    } else if (talk?.connected) {
      say(turn);
    } else {
      void connect.send({ id }, ({ turn }) => say(turn));
    }
  }

  function reconnect() {
    setSending(false);
    setPart("talk");
    void connect.send({ id });
  }

  const last = entries.at(-1);
  const lastAsked = entries.findLast(({ kind }) => kind === "user")?.place ?? 0;
  // The notice under them says it.
  const shown =
    isLost && last?.kind === "disconnected" ? entries.slice(0, -1) : entries;
  const settled = entries.filter(({ tool }) => tool && isSettled(tool)).length;
  const isWaiting = ({ tool }: Entry) =>
    permissions.some(({ toolId }) => toolId === tool?.id);
  const isCurrent = (entry: Entry) =>
    isRunning &&
    !turn.cancelRequested &&
    entry.place > lastAsked &&
    !isWaiting(entry) &&
    isActivity(entry, entry === last);

  return (
    <>
      <Announcement>
        {question ?? (hasFinished ? t("turn.finished", { agent }) : "")}
      </Announcement>
      {talk && (
        <Actions
          talk={talk}
          part={part}
          onPart={setPart}
          reconnect={{ onClick: reconnect, disabled: connect.busy }}
          t={t}
        />
      )}
      <Conversation
        instead={
          talk &&
          part === "changes" && (
            <FolderChanges
              context={context}
              workspaceId={talk.workspaceId}
              revision={`${turn?.id} ${turn?.status} ${settled}`}
              view={review}
              t={t}
            />
          )
        }
        dock={
          <>
            {isNew ? (
              start.notice
            ) : (
              <CommandStatus
                command={report}
                finalFocus={field}
                explain={(error, t) => refusalText(error, t, agent)}
                remedy={refusalRemedy(context, t)}
                t={t}
              />
            )}
            {request && question !== undefined && (
              <PermissionCard
                key={request.id}
                request={request}
                tool={asking}
                question={question}
                others={others.length}
                cwd={cwd}
                isSending={answer.running}
                isHeld={answer.busy}
                takesFocusRef={takesFocus}
                field={field}
                onAnswer={({ id: optionId }) =>
                  void answer.send({ id, permissionId: request.id, optionId })
                }
                t={t}
              />
            )}
            <MessageField
              ref={field}
              label={t("message")}
              placeholder={
                agent ? t("message.placeholder", { agent }) : t("message")
              }
              value={draft.text}
              onValueChange={draft.edit}
              sendLabel={t("message.send")}
              onSend={send}
              isPending={
                isNew
                  ? start.isRunning
                  : isSending && (connect.running || prompt.running)
              }
              isHeld={
                isNew ? start.isHeld : !talk || connect.busy || prompt.busy
              }
              stop={
                isRunning
                  ? {
                      label: t(turn.cancelRequested ? "stopping" : "stop"),
                      isPending: turn.cancelRequested || cancel.running,
                      isAside: request !== undefined,
                      onStop: () => void cancel.send({ id, turnId: turn.id }),
                    }
                  : undefined
              }
            />
          </>
        }
      >
        {isNew ? (
          <PanelCenter>
            {agent && !isAgentShown && (
              <EmptyState
                icon={Message}
                title={t(start.isRunning ? "talk.starting" : "talk.ask", {
                  agent,
                })}
                style={{ marginBlockEnd: `calc(-1 * ${space.s6})` }}
              />
            )}
            <div
              style={{
                width: "100%",
                maxWidth: `calc(24rem + 2 * ${layout.edgeGutter})`,
                marginInline: "auto",
                paddingInline: layout.edgeGutter,
                paddingBlockEnd: space.s8,
              }}
            >
              <Form
                onSubmit={(event) => {
                  event.preventDefault();
                  field.current?.focus();
                }}
              >
                {start.form}
              </Form>
            </div>
          </PanelCenter>
        ) : talk && shown.length > 0 ? (
          <Transcript
            label={t("part.talk")}
            items={shown}
            keyOf={keyOf}
            partOf={partOf}
            renderItem={(entry) => (
              <TranscriptEntry
                entry={entry}
                isCurrent={isCurrent(entry)}
                isWaiting={isWaiting(entry)}
                isOver={!isRunning || entry.place < lastAsked}
                cwd={cwd}
                agent={agent}
                t={t}
              />
            )}
            header={
              <Heading
                talk={talk}
                here={context.workspace?.workspaceId}
                agent={isAgentShown ? agent : undefined}
                t={t}
              />
            }
            footer={
              connect.running ? (
                <ActivityLine
                  icon={Plug}
                  label={t("talk.starting", { agent })}
                  active
                />
              ) : isRunning ? (
                !request &&
                !(last && isCurrent(last)) && (
                  <ActivityLine
                    icon={Brain}
                    active
                    label={t(
                      turn.cancelRequested ? "stopping" : "talk.working",
                    )}
                  />
                )
              ) : (
                turn && (
                  <TurnEnd
                    turn={turn}
                    agent={agent}
                    onReconnect={talk.connected ? undefined : reconnect}
                    t={t}
                  />
                )
              )
            }
            latestLabel={t("talk.latest")}
          />
        ) : (
          <Unsaid
            context={context}
            reading={reading}
            agent={agent}
            isStarting={connect.running}
            t={t}
          />
        )}
      </Conversation>
    </>
  );
}
