import { useRef, useState, type ReactNode, type RefObject } from "react";
import type { Translate, WorkbenchContext } from "@flame/component-sdk";
import { Copy, Ellipsis, Message, Plug, Stop } from "@flame/icons/react";
import {
  ActivityLine,
  Announcement,
  Button,
  Conversation,
  Dropdown,
  EmptyState,
  Form,
  Icon,
  Label,
  MessageField,
  Notice,
  PanelCenter,
  RecordActions,
  RecordMeta,
  SegmentedControl,
  Tooltip,
  Transcript,
  TranscriptLoading,
  useCopy,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import { isSettled } from "./activity";
import { CommandNotice } from "./commandNotice";
import { FIRST_PLACE, FolderChanges } from "./folderChanges";
import { METHODS } from "./methods";
import type { Operations, Turn } from "./operations";
import { PermissionCard, questionOf } from "./permissionCard";
import { refusalCode, refusalText } from "./refusals";
import { folderName } from "./sessions";
import { isActivity, partOf, TranscriptEntry } from "./transcript";
import { useCommand } from "./useCommand";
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
  if (status === "unconfirmed")
    return (
      <Notice
        status="warning"
        action={onReconnect && { label: t("reconnect"), onClick: onReconnect }}
      >
        {t("turn.unconfirmed", { agent })}
      </Notice>
    );
  switch (stopReason) {
    case "cancelled":
      return <ActivityLine icon={Stop} label={t("turn.stopped")} />;
    case "max_tokens":
    case "max_turn_requests":
    case "refusal":
      return (
        <Notice status="warning">{t(`turn.${stopReason}`, { agent })}</Notice>
      );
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
  const copy = useCopy(nativeId, t("copyId"));
  return (
    <RecordActions>
      <SegmentedControl
        size="sm"
        aria-label={t("part.label")}
        value={part}
        onValueChange={onPart}
      >
        {PARTS.map((value) => (
          <SegmentedControl.Item key={value} value={value}>
            {t(`part.${value}`)}
          </SegmentedControl.Item>
        ))}
      </SegmentedControl>
      <Dropdown>
        <Tooltip.Button
          aria-label={t("more")}
          variant="ghost"
          size="sm"
          isIconOnly
        >
          <Icon glyph={Ellipsis} />
        </Tooltip.Button>
        <Dropdown.Popover placement="bottom end" offset={6}>
          <Dropdown.Menu aria-label={t("more")}>
            {!connected && (
              <Dropdown.Item {...reconnect}>
                <Icon glyph={Plug} size="md" />
                <Label>{t("reconnect")}</Label>
              </Dropdown.Item>
            )}
            <Dropdown.Item onClick={() => void copy()}>
              <Icon glyph={Copy} size="md" />
              <Label>{t("copyId")}</Label>
            </Dropdown.Item>
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
    </RecordActions>
  );
}

/** What a session is known by, as far as that is not what the reader has anyway. */
function Heading({
  talk: { cwd, entries },
  here,
  agent,
  t,
}: {
  talk: Talk;
  here: string | undefined;
  agent: string | undefined;
  t: Translate;
}) {
  const known = [agent, cwd !== here && cwd].filter(Boolean).join(" · ");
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
  reading: { value, error, loading, reload },
  agent,
  isStarting,
  t,
}: {
  reading: TalkReading;
  agent: string;
  isStarting: boolean;
  t: Translate;
}) {
  if (value)
    return (
      <PanelCenter>
        <EmptyState
          icon={Message}
          title={t(isStarting ? "talk.starting" : "talk.ask", { agent })}
          sub={folderName(value.cwd)}
        />
      </PanelCenter>
    );
  if (error === undefined)
    return <TranscriptLoading label={t("common.loading")} />;
  const isGone = refusalCode(error) === "session_unavailable";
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
              isPending={loading}
              onClick={reload}
            >
              {t("common.retry")}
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
  text,
  onText,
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
  text: string;
  onText(text: string): void;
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
  const [isSending, setSending] = useState(false);
  const review = useRef(FIRST_PLACE);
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
        text,
        ...(after && { previousTurn: after.id }),
        ...(after?.status === "unconfirmed" && { continue: true }),
      },
      () => onText(""),
    );

  function send() {
    setSending(true);
    setPart("talk");
    if (isNew) start.onStart();
    else if (talk?.connected) say(turn);
    else void connect.send({ id }, ({ turn }) => say(turn));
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
              cwd={cwd}
              revision={`${turn?.id} ${turn?.status} ${settled}`}
              place={review}
              t={t}
            />
          )
        }
        dock={
          <>
            {isNew ? (
              start.notice
            ) : (
              <CommandNotice
                commands={[connect, prompt, cancel, answer]}
                agent={agent}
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
                takesFocus={takesFocus}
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
              placeholder={t("message.placeholder", { agent })}
              value={text}
              onValueChange={onText}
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
            <EmptyState
              icon={Message}
              title={t(start.isRunning ? "talk.starting" : "talk.ask", {
                agent,
              })}
              style={{ paddingBlockEnd: space.s6 }}
            />
            <Form
              style={{
                width: "100%",
                maxWidth: `calc(24rem + 2 * ${layout.edgeGutter})`,
                marginInline: "auto",
                paddingInline: layout.edgeGutter,
                paddingBlockEnd: space.s8,
              }}
              onSubmit={(event) => {
                event.preventDefault();
                field.current?.focus();
              }}
            >
              {start.form}
            </Form>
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
                here={context.workspace?.hostPath}
                agent={isAgentShown ? agent : undefined}
                t={t}
              />
            }
            footer={
              connect.running ? (
                <ActivityLine label={t("talk.starting", { agent })} />
              ) : isRunning ? (
                !request &&
                !(last && isCurrent(last)) && (
                  <ActivityLine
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
