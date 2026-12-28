import { useState } from "react";
import {
  Button,
  CommentForm,
  CommentList,
  type CommentListProps,
  CommentThread,
  Markdown,
  Metadata,
  RecordGroup,
  RecordMeta,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

function discussion(locale: LabLocale, formatted = false) {
  const copy = foundationMessages[locale];
  return [
    { id: "a", author: copy.commentPerson, time: "09:08", text: copy.commentStart },
    {
      id: "b",
      author: copy.commentFriend,
      time: (
        <>
          09:12 <span>{copy.commentMarked}</span>
        </>
      ),
      text: formatted ? copy.commentBold : copy.commentNext,
    },
  ];
}

export function CommentListExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const formatted = variant === views.formatted.id;
  const [quote, setQuote] = useState<string>();
  const messages = discussion(locale, formatted);
  const quoted = messages.find(({ id }) => id === quote);
  const renderText = formatted
    ? (text: string) => <Markdown size="sm">{text}</Markdown>
    : undefined;
  return (
    <RecordGroup>
      <CommentList
        messages={messages.map((message) => ({
          ...message,
          actions: (
            <Button
              size="sm"
              variant="ghost"
              aria-pressed={message.id === quote}
              onClick={() => {
                const next = quote === message.id ? undefined : message.id;
                setQuote(next);
                observe("quote", next ?? null);
              }}
            >
              {copy.commentCitation}
            </Button>
          ),
        }))}
        renderText={renderText}
      />
      {quoted && <Markdown size="sm">{`> ${quoted.author} · ${quoted.text}`}</Markdown>}
    </RecordGroup>
  );
}

export function CommentThreadExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [messages, setMessages] = useState<CommentListProps["messages"]>(() => discussion(locale));
  const [draft, setDraft] = useState(variant === views.retained.id ? copy.commentReplyDraft : "");
  const [resolved, setResolved] = useState(variant === views.resolved.id);
  return (
    <RecordGroup variant="list">
      <CommentThread
        subject={copy.commentOrigin}
        messages={messages}
        defaultOpen={variant !== views.collapsed.id}
        status={
          (resolved || draft) && (
            <RecordMeta>
              {resolved && <span>{copy.commentResolved}</span>}
              {draft && <span>{copy.commentDraft}</span>}
            </RecordMeta>
          )
        }
        quote={copy.commentQuote}
      >
        <CommentForm
          labels={{
            field: copy.commentReply,
            actions: copy.commentActions,
            submit: copy.commentReply,
          }}
          value={draft}
          onValueChange={setDraft}
          onSubmit={(text) => {
            setMessages([
              ...messages,
              {
                id: String(messages.length),
                author: copy.commentSelf,
                time: copy.commentJustNow,
                text,
              },
            ]);
            setDraft("");
            observe("reply", text);
          }}
          auxiliaryAction={
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setResolved(!resolved);
                observe("resolved", !resolved);
              }}
            >
              {resolved ? copy.commentReopen : copy.commentResolve}
            </Button>
          }
        />
      </CommentThread>
    </RecordGroup>
  );
}

export function CommentFormExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const invalid = variant === views.invalid.id;
  const disabled = variant === views.disabled.id;
  const [draft, setDraft] = useState(
    invalid ? copy.commentStart : disabled ? copy.commentReplyDraft : "",
  );
  const [last, setLast] = useState("");
  return (
    <CommentForm
      labels={{ field: copy.commentLabel, actions: copy.commentActions, submit: copy.commentPost }}
      limit={invalid ? { max: 12, message: copy.commentLimit } : undefined}
      value={draft}
      submitDisabled={disabled}
      onValueChange={setDraft}
      onSubmit={(text) => {
        setLast(text);
        setDraft("");
        observe("submit", text);
      }}
    >
      {last && (
        <Metadata>
          {copy.commentSelf} · {last}
        </Metadata>
      )}
    </CommentForm>
  );
}
