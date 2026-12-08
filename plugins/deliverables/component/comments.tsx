import { useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  FormField,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordSummary,
  TextArea,
  Toolbar,
  ToggleButtonGroup,
  ToggleButton,
  ListRow,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { FIELD_LIMITS } from "../contracts/limits";
import { formatTimestamp } from "./archive";
import { selectionPreamble, type LiveState, type useHandoff } from "./live";
import type { DocumentRead, Thread } from "./types";

// What a new comment is anchored to: the editor's selected object and its
// text now, or the whole document.
export type CommentTarget = { object: string; quote: string; label: string };

export function quoteOf(text: string): string {
  const characters = Array.from(text);
  return characters.length > FIELD_LIMITS.quote
    ? characters.slice(0, FIELD_LIMITS.quote - 1).join("") + "…"
    : text;
}

export function commentLocation(
  { documentId, anchor }: Thread,
  viewed: DocumentRead["revision"],
  describe: (object: string) => string | undefined,
  t: Translate,
) {
  const { object, revision } = anchor;
  if (!object) return { label: t("comments.document") };
  const atSource = revision === viewed.id;
  // Word reuses block positions after insertions and deletions.
  const label =
    atSource || viewed.format !== "docx" ? describe(object) : undefined;
  if (label)
    return { label, target: { id: documentId, revision: viewed.id, object } };
  if (atSource) return { label: t("comments.gone") };
  return {
    label: t("comments.originalRevision"),
    target: { id: documentId, revision, object },
  };
}

function Reference({
  thread,
  label,
  document,
  handoff,
  t,
}: {
  thread: Thread;
  label: string;
  document: DocumentRead;
  handoff: ReturnType<typeof useHandoff>;
  t: Translate;
}) {
  return (
    <Button
      onClick={() =>
        handoff.hand(
          {
            label: `${t("comments.title")} · ${label}`,
            text: [
              ...selectionPreamble(document),
              `Comment thread: ${thread.id}`,
              `Anchored to revision ${thread.anchor.revision}${thread.anchor.object ? `, object ${thread.anchor.object}` : ""}`,
              ...(thread.anchor.quote
                ? [`Quoted then: ${JSON.stringify(thread.anchor.quote)}`]
                : []),
              `Comment: ${thread.messages[0]!.body}`,
              "Read the thread with the Deliverables threads tool, make the change it asks for, and answer with reply naming the revision that addresses it.",
            ].join("\n"),
          },
          {
            document: document.document.id,
            revision: thread.anchor.revision,
            object: thread.anchor.object,
          },
        )
      }
      variant="ghost"
    >
      {handoff.label}
    </Button>
  );
}

function ThreadEntry({
  state,
  document,
  thread,
  describe,
  handoff,
  dateTime,
  t,
}: {
  state: LiveState;
  document: DocumentRead;
  thread: Thread;
  describe(object: string): string | undefined;
  handoff: ReturnType<typeof useHandoff>;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const [reply, setReply] = useState("");
  const target = { id: thread.documentId, thread: thread.id };
  const { label, target: location } = commentLocation(
    thread,
    document.revision,
    describe,
    t,
  );
  const first = thread.messages[0]!;
  return (
    <ListRow>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            <RecordSummary
              title={label}
              description={first.body}
              status={
                thread.status === "resolved" && (
                  <Metadata>{t("comments.resolved")}</Metadata>
                )
              }
            />
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            {thread.anchor.quote && (
              <Metadata>
                {t("comments.quote")} {thread.anchor.quote}
              </Metadata>
            )}
            {thread.messages.map((message) => (
              <RecordGroup key={message.id}>
                <Metadata>
                  {t(`comments.author.${message.author.origin}`)} ·{" "}
                  {formatTimestamp(message.createdAt, dateTime)}
                </Metadata>
                <RecordBody>{message.body}</RecordBody>
                {message.revision && (
                  <Button
                    onClick={() =>
                      state.open({
                        id: thread.documentId,
                        revision: message.revision!,
                      })
                    }
                    variant="ghost"
                  >
                    {t("comments.revision", {
                      id: message.revision.slice(0, 12),
                    })}
                  </Button>
                )}
              </RecordGroup>
            ))}
            <FormField label={t("comments.reply")}>
              <TextArea
                rows={2}
                value={reply}
                onChange={(event) => setReply(event.target.value)}
              />
            </FormField>
            <Toolbar label={t("comments.actions")}>
              <Button
                variant="primary"
                disabled={state.blocked || !reply.trim()}
                onClick={() =>
                  void state
                    .run(METHODS.reply, { ...target, body: reply.trim() })
                    .then((value) => {
                      if (value) setReply("");
                    })
                }
              >
                {t("comments.reply")}
              </Button>
              <Button
                disabled={state.blocked}
                onClick={() =>
                  void state.run(
                    thread.status === "open" ? METHODS.resolve : METHODS.reopen,
                    target,
                  )
                }
                variant="ghost"
              >
                {t(
                  thread.status === "open"
                    ? "comments.resolve"
                    : "comments.reopen",
                )}
              </Button>
              {location && (
                <Button onClick={() => state.open(location)} variant="ghost">
                  {t("comments.locate")}
                </Button>
              )}
              <Reference
                thread={thread}
                label={label}
                document={document}
                handoff={handoff}
                t={t}
              />
            </Toolbar>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </ListRow>
  );
}

// Comments anchor to the revision the editor shows. A thread whose object is
// not in that revision keeps its original quote and says so.
export function Comments({
  state,
  document,
  selection,
  describe,
  handoff,
  dateTime,
  t,
}: {
  state: LiveState;
  document: DocumentRead;
  selection?: CommentTarget;
  describe(object: string): string | undefined;
  handoff: ReturnType<typeof useHandoff>;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const [body, setBody] = useState("");
  const [all, setAll] = useState(false);
  const threads = state.threads?.value?.entries ?? [];
  const open = threads.filter((thread) => thread.status === "open").length;
  const shown = all
    ? threads
    : threads.filter((thread) => thread.status === "open");
  const add = () => {
    const captured = body.trim();
    void state
      .run(METHODS.comment, {
        id: document.document.id,
        revision: document.revision.id,
        ...(selection
          ? { object: selection.object, quote: quoteOf(selection.quote) }
          : {}),
        body: captured,
      })
      .then((value) => {
        if (value) setBody("");
      });
  };
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {open
            ? t("comments.titleOpen", { count: open })
            : t("comments.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <FormField
            label={
              selection
                ? t("comments.on", { target: selection.label })
                : t("comments.onDocument")
            }
          >
            <TextArea
              rows={2}
              value={body}
              onChange={(event) => setBody(event.target.value)}
            />
          </FormField>
          <Button
            disabled={state.blocked || !body.trim()}
            onClick={add}
            variant="ghost"
          >
            {t("comments.add")}
          </Button>
          {threads.length > 0 && (
            <ToggleButtonGroup
              aria-label={t("comments.filter")}
              disallowEmptySelection
              value={[all ? "all" : "open"]}
              onValueChange={([value]) =>
                value !== undefined && setAll(value === "all")
              }
            >
              <ToggleButton value="open">{t("comments.open")}</ToggleButton>
              <ToggleButton value="all">{t("comments.all")}</ToggleButton>
            </ToggleButtonGroup>
          )}
          {shown.length ? (
            <RecordGroup variant="list" aria-label={t("comments.title")}>
              {shown.map((thread) => (
                <ThreadEntry
                  key={thread.id}
                  state={state}
                  document={document}
                  thread={thread}
                  describe={describe}
                  handoff={handoff}
                  dateTime={dateTime}
                  t={t}
                />
              ))}
            </RecordGroup>
          ) : (
            <Metadata>
              {t(threads.length ? "comments.noneOpen" : "comments.none")}
            </Metadata>
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
