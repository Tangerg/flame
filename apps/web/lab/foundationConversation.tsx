import { createTranslator } from "@flame/component-sdk";
import { CircleAlert, FileText, Terminal, Bot, PanelRight, Stop, Pencil } from "@flame/icons/react";
import { space } from "@flame/ui/tokens.stylex";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  ActivityFold,
  ActivityLine,
  ActivityLink,
  ActivityText,
  ReaderDialog,
  Icon,
  Tooltip,
  activityLine,
  Button,
  Conversation,
  MessageActions,
  MessageFrame,
  CopyButton,
  isImeKey,
  Markdown,
  MessageField,
  RecordBody,
  DecisionBar,
  RequestCard,
  ScrollRegion,
  SegmentedControl,
  SentMessage,
  TextArea,
  Transcript,
  TranscriptLoading,
  type TranscriptPart,
} from "@flame/ui";
import { RatingBarExample } from "./foundationRating";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

const layout = stylex.create({
  reader: { display: "flex", flexDirection: "column", minWidth: 0, height: "min(23rem, 85dvh)" },
  notes: { paddingInline: space.s4 },
  message: {
    containerType: "inline-size",
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-end",
  },
});
const file = "riverside/2026-05/observations.md";
type Copy = (typeof foundationMessages)[LabLocale];
type Entry = { part: TranscriptPart; text: string };
const foldLabels = (copy: Copy) => ({ unfold: copy.moreText, fold: copy.lessText });
const fieldLabels = (copy: Copy) => ({
  label: copy.composeText,
  placeholder: copy.messagePrompt,
  sendLabel: copy.sendText,
});

function Notes({
  copy,
  items,
  actions,
}: {
  copy: Copy;
  items: Entry[];
  actions?: LabExampleProps;
}) {
  return (
    <Transcript
      label={copy.conversationTitle}
      items={items.map((item, i) => ({ ...item, id: String(i) }))}
      keyOf={(item) => item.id}
      partOf={(item) => item.part}
      latestLabel={copy.latestText}
      renderItem={({ part, text, id }) => {
        switch (part) {
          case "sent":
            return <SentMessage labels={foldLabels(copy)}>{text}</SentMessage>;
          case "activity":
            return (
              <ActivityLine
                icon={FileText}
                label={copy.readNotes}
                detail={{ kind: "path", value: file }}
              >
                <RecordBody>{text}</RecordBody>
              </ActivityLine>
            );
          case "reply":
            return actions ? (
              <ReplyWithActions {...actions} text={text} pinned={id === String(items.length - 1)} />
            ) : (
              <Markdown>{text}</Markdown>
            );
        }
      }}
    />
  );
}

function messages(copy: Copy): Entry[] {
  return [
    { part: "sent", text: copy.beaconQuestion },
    { part: "activity", text: copy.readerJournal },
    { part: "reply", text: copy.beaconAnswer },
  ];
}

export function TranscriptExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const items = messages(copy);
  if (variant === views.scrolling.id) {
    items.unshift(
      { part: "sent", text: copy.readerJournal },
      { part: "reply", text: copy.readerBody },
    );
    items.push(
      ...copy.readerJournal.split("\n\n").map((text) => ({ part: "reply" as const, text })),
    );
  }
  return (
    <div {...stylex.props(layout.reader)}>
      {variant === views.loading.id ? (
        <TranscriptLoading label={copy.waitingMessages} />
      ) : (
        <Notes copy={copy} items={items} />
      )}
    </div>
  );
}

export function ConversationExample(props: LabExampleProps) {
  const { locale, variant, observe } = props;
  const copy = foundationMessages[locale];
  const [items, setItems] = useState(() => messages(copy));
  const [held, hold] = useState(variant === views.held.id);
  const [page, setPage] = useState<"talk" | "notes">("talk");
  const [value, setValue] = useState("");
  const field = useRef<HTMLTextAreaElement>(null);
  function answer(allow: boolean) {
    hold(false);
    setItems([...items, { part: "reply", text: allow ? copy.requestShared : copy.requestRefused }]);
    observe("allow", allow);
    field.current?.focus();
  }
  return (
    <div {...stylex.props(layout.reader)}>
      <Conversation
        instead={
          page === "notes" && (
            <ScrollRegion label={copy.readerTitle}>
              <div {...stylex.props(layout.notes)}>
                <RecordBody>{copy.readerJournal}</RecordBody>
              </div>
            </ScrollRegion>
          )
        }
        dock={
          <>
            {variant === views.instead.id && (
              <SegmentedControl
                size="sm"
                aria-label={copy.conversationTitle}
                value={page}
                options={[
                  { value: "talk", label: copy.conversationTitle },
                  { value: "notes", label: copy.readerTitle },
                ]}
                onValueChange={(next) => {
                  setPage(next);
                  observe("page", next);
                }}
              />
            )}
            {held && (
              <RequestCard
                question={copy.requestShare}
                answers={
                  <>
                    <DecisionBar.Action variant="tertiary" onClick={() => answer(false)}>
                      {copy.decline}
                    </DecisionBar.Action>
                    <DecisionBar.Action onClick={() => answer(true)}>
                      {copy.allowOnce}
                    </DecisionBar.Action>
                  </>
                }
              >
                <RecordBody>{copy.readerTitle}</RecordBody>
              </RequestCard>
            )}
            <MessageField
              {...fieldLabels(copy)}
              ref={field}
              value={value}
              onValueChange={setValue}
              isHeld={held}
              onSend={() => {
                setItems([...items, { part: "sent", text: value }]);
                observe("send.length", value.length);
                setValue("");
                field.current?.focus();
              }}
            />
          </>
        }
      >
        <Notes
          copy={copy}
          items={items}
          actions={variant === views.replyActions.id ? props : undefined}
        />
      </Conversation>
    </div>
  );
}

export function MessageFieldExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const pending = variant === views.pending.id;
  const [running, setRunning] = useState(variant === views.running.id);
  const [value, setValue] = useState(variant === views.plain.id ? "" : copy.beaconQuestion);
  const [sent, setSent] = useState("");
  const field = useRef<HTMLTextAreaElement>(null);
  return (
    <div {...stylex.props(styles.stack)}>
      {sent && <SentMessage labels={foldLabels(copy)}>{sent}</SentMessage>}
      <MessageField
        {...fieldLabels(copy)}
        ref={field}
        value={value}
        onValueChange={setValue}
        isHeld={variant === views.held.id}
        isPending={pending}
        stop={
          running
            ? {
                label: copy.stopText,
                isPending: false,
                onStop() {
                  setRunning(false);
                  observe("stop");
                },
              }
            : undefined
        }
        onSend={() => {
          setSent(value);
          setValue("");
          observe("send.length", value.length);
          field.current?.focus();
        }}
      />
    </div>
  );
}

export function SentMessageExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const summary = variant === views.summary.id;
  const [text, setText] = useState(copy.readerBody);
  const [draft, setDraft] = useState<string>();
  const edit = useRef<HTMLButtonElement>(null);
  if (variant !== views.editable.id) {
    return (
      <SentMessage
        labels={
          summary ? { unfold: copy.originalText, fold: copy.summarizeText } : foldLabels(copy)
        }
        preview={summary ? copy.beaconAnswer : undefined}
      >
        {copy.readerJournal}
      </SentMessage>
    );
  }
  function close(save: boolean) {
    if (save && draft !== undefined) setText(draft);
    setDraft(undefined);
    observe(save ? "save" : "cancel");
    requestAnimationFrame(() => edit.current?.focus());
  }
  return (
    <div {...stylex.props(layout.message)}>
      <SentMessage.Row
        editing={draft !== undefined}
        actions={
          <MessageActions.Button
            ref={edit}
            icon={Pencil}
            label={copy.editMessage}
            onClick={() => {
              setDraft(text);
              observe("edit");
            }}
          />
        }
      >
        <SentMessage.Bubble
          editor={
            draft !== undefined && (
              <div {...stylex.props(styles.stack)}>
                <TextArea
                  autoFocus
                  rows={3}
                  aria-label={copy.editMessage}
                  value={draft}
                  onChange={(event) => setDraft(event.currentTarget.value)}
                  onKeyDown={(event) => {
                    if (event.key === "Escape" && !isImeKey(event.nativeEvent)) {
                      event.preventDefault();
                      close(false);
                    }
                  }}
                />
                <div {...stylex.props(styles.row)}>
                  <Button variant="tertiary" size="sm" onClick={() => close(false)}>
                    {copy.cancel}
                  </Button>
                  <Button size="sm" disabled={!draft.trim()} onClick={() => close(true)}>
                    {copy.saveText}
                  </Button>
                </div>
              </div>
            )
          }
        >
          <SentMessage.Body labels={foldLabels(copy)}>
            <RecordBody>{text}</RecordBody>
          </SentMessage.Body>
        </SentMessage.Bubble>
      </SentMessage.Row>
    </div>
  );
}

function ReplyWithActions({
  text,
  pinned,
  ...props
}: LabExampleProps & { text: string; pinned: boolean }) {
  const { locale, variant } = props;
  return (
    <MessageFrame>
      <span data-copyable="">{text}</span>
      <MessageActions pinned={pinned}>
        <CopyButton
          label={foundationMessages[locale].copy}
          copiedLabel={createTranslator({}, locale)("common.copied")}
          material={text}
        />
        <RatingBarExample
          {...props}
          variant={variant === "rated" ? views.stored.id : views.plain.id}
        />
      </MessageActions>
    </MessageFrame>
  );
}

export function MessageActionsExample(props: LabExampleProps) {
  const { locale, variant } = props;
  const copy = foundationMessages[locale];
  const copied = createTranslator({}, locale)("common.copied");
  return (
    <div {...stylex.props(styles.stack)}>
      <SentMessage
        labels={foldLabels(copy)}
        actions={
          <CopyButton label={copy.copy} copiedLabel={copied} material={copy.beaconQuestion} />
        }
      >
        {copy.beaconQuestion}
      </SentMessage>
      <ReplyWithActions {...props} text={copy.beaconAnswer} pinned={variant !== "earlier"} />
    </div>
  );
}

export function ActivityLineExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [running, setRunning] = useState(variant === views.running.id);
  if (variant === views.running.id) {
    return (
      <ActivityLine
        icon={FileText}
        detail={{ kind: "path", value: file }}
        label={running ? copy.readingNotes : copy.readNotes}
        active={running}
        status={running ? undefined : copy.taskStopped}
        controls={
          running && (
            <Tooltip.Button
              aria-label={copy.stopText}
              isIconOnly
              size="sm"
              variant="ghost"
              onClick={() => {
                setRunning(false);
                observe("running", false);
              }}
            >
              <Icon glyph={Stop} />
            </Tooltip.Button>
          )
        }
      />
    );
  }
  if (variant === views.warning.id) {
    return (
      <ActivityLine
        icon={CircleAlert}
        detail={{ kind: "path", value: file }}
        label={copy.readNotes}
        tone="warning"
        status={copy.actionFailed}
      >
        <RecordBody>{copy.missingNotes}</RecordBody>
      </ActivityLine>
    );
  }
  return (
    <>
      <ActivityLine
        icon={FileText}
        detail={{ kind: "path", value: file }}
        label={copy.readNotes}
        actions={
          <Tooltip.Button
            aria-label={copy.open}
            isIconOnly
            size="sm"
            variant="ghost"
            onClick={() => observe("open", file)}
          >
            <Icon glyph={PanelRight} />
          </Tooltip.Button>
        }
      >
        <RecordBody>{copy.readerBody}</RecordBody>
      </ActivityLine>
      <ActivityLine
        icon={Terminal}
        detail={{ kind: "machine", value: "wc -l " + file }}
        label={copy.runCommand}
      >
        <RecordBody>24</RecordBody>
      </ActivityLine>
    </>
  );
}

const logFile = "fieldwork/east-bank/2026-05/first-ferry/observations.md";

export function ActivityTextExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [wrap, setWrap] = useState(variant === views.wrapped.id);
  return (
    <div {...stylex.props(styles.stack)}>
      <ActivityText value={copy.readerBody} wrap={wrap} />
      <ActivityText value={{ kind: "path", value: logFile }} wrap={wrap} />
      <ActivityText value={{ kind: "machine", value: "wc -l " + logFile }} wrap={wrap} />
      <Button
        size="sm"
        variant="tertiary"
        aria-pressed={wrap}
        onClick={() => {
          setWrap(!wrap);
          observe("wrapped", !wrap);
        }}
      >
        {views.wrapped.title[locale]}
      </Button>
    </div>
  );
}

export function ActivityFoldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [running, setRunning] = useState(variant === views.running.id);
  const [open, setOpen] = useState(running);
  return (
    <div {...stylex.props(styles.stack)}>
      <ActivityFold
        label={running ? undefined : copy.workedFor}
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          observe("open", next);
        }}
      >
        <ActivityLine
          icon={FileText}
          detail={{ kind: "path", value: logFile }}
          label={copy.readNotes}
        >
          <RecordBody>{copy.readerBody}</RecordBody>
        </ActivityLine>
        <ActivityLine
          icon={Terminal}
          detail={{ kind: "machine", value: "wc -l " + logFile }}
          label={copy.runCommand}
          active={running}
        />
      </ActivityFold>
      <div {...stylex.props(activityLine.text)}>{copy.countedLines}</div>
      <Button
        size="sm"
        variant="tertiary"
        onClick={() => {
          setRunning(!running);
          setOpen(!running);
          observe("running", !running);
        }}
      >
        {running ? copy.finishSteps : copy.stepRestart}
      </Button>
    </div>
  );
}

export function ActivityLinkExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [running, setRunning] = useState(variant === views.running.id);
  const [open, setOpen] = useState(false);
  const origin = useRef<HTMLElement>(null);
  return (
    <>
      <ActivityLink
        icon={Bot}
        label={copy.noteTask}
        active={running}
        current={open}
        status={
          running ? copy.stepCurrent : variant === views.running.id ? copy.taskStopped : undefined
        }
        note={running ? copy.readingNotes : copy.bankFerry}
        onOpen={(button) => {
          origin.current = button;
          setOpen(true);
          observe("open", true);
        }}
        actions={
          running && (
            <Tooltip.Button
              aria-label={copy.stopText}
              isIconOnly
              size="sm"
              variant="ghost"
              onClick={() => {
                setRunning(false);
                observe("running", false);
              }}
            >
              <Icon glyph={Stop} />
            </Tooltip.Button>
          )
        }
      />
      <ReaderDialog
        open={open}
        finalFocus={origin}
        title={copy.reviewNotes}
        closeLabel={copy.close}
        onClose={() => {
          setOpen(false);
          observe("open", false);
        }}
      >
        {copy.readerJournal}
      </ReaderDialog>
    </>
  );
}
