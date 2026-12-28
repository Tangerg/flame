import { CircleAlert, FileText, Terminal } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  ActivityLine,
  Button,
  Conversation,
  isImeKey,
  Markdown,
  MessageField,
  RecordBody,
  RequestCard,
  SentMessage,
  TextArea,
  Transcript,
  TranscriptLoading,
  type TranscriptPart,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

const layout = stylex.create({
  reader: { display: "flex", flexDirection: "column", minWidth: 0, height: "min(23rem, 85dvh)" },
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

function Notes({ copy, items }: { copy: Copy; items: Entry[] }) {
  return (
    <Transcript
      label={copy.conversationTitle}
      items={items.map((item, i) => ({ ...item, id: String(i) }))}
      keyOf={(item) => item.id}
      partOf={(item) => item.part}
      latestLabel={copy.latestText}
      renderItem={({ part, text }) => {
        switch (part) {
          case "sent":
            return <SentMessage labels={foldLabels(copy)}>{text}</SentMessage>;
          case "activity":
            return (
              <ActivityLine icon={FileText} label={copy.readNotes} path={file}>
                <RecordBody>{text}</RecordBody>
              </ActivityLine>
            );
          case "reply":
            return <Markdown size="sm">{text}</Markdown>;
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

export function ConversationExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [items, setItems] = useState(() => messages(copy));
  const [held, hold] = useState(variant === views.held.id);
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
        dock={
          <>
            {held && (
              <RequestCard
                question={copy.requestShare}
                answers={
                  <>
                    <RequestCard.Action variant="tertiary" onClick={() => answer(false)}>
                      {copy.decline}
                    </RequestCard.Action>
                    <RequestCard.Action onClick={() => answer(true)}>
                      {copy.allowOnce}
                    </RequestCard.Action>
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
        <Notes copy={copy} items={items} />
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
  if (variant !== views.editable.id)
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
  function close(save: boolean) {
    if (save && draft !== undefined) setText(draft);
    setDraft(undefined);
    observe(save ? "save" : "cancel");
    requestAnimationFrame(() => edit.current?.focus());
  }
  return (
    <div {...stylex.props(layout.message)}>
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
      {draft === undefined && (
        <Button
          ref={edit}
          size="sm"
          variant="ghost"
          onClick={() => {
            setDraft(text);
            observe("edit");
          }}
        >
          {copy.editMessage}
        </Button>
      )}
    </div>
  );
}

export function ActivityLineExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  if (variant === views.running.id) return <ActivityLine path={file} label={copy.readingNotes} />;
  if (variant === views.warning.id)
    return (
      <ActivityLine
        icon={CircleAlert}
        path={file}
        label={copy.readNotes}
        tone="warning"
        status={copy.actionFailed}
      >
        <RecordBody>{copy.missingNotes}</RecordBody>
      </ActivityLine>
    );
  return (
    <>
      <ActivityLine icon={FileText} path={file} label={copy.readNotes}>
        <RecordBody>{copy.readerBody}</RecordBody>
      </ActivityLine>
      <ActivityLine icon={Terminal} detail={"wc -l " + file} isCode label={copy.runCommand}>
        <RecordBody>24</RecordBody>
      </ActivityLine>
    </>
  );
}
