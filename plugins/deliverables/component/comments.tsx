import { useState } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  Disclosure,
  FormActions,
  FormField,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  TextArea,
  Toolbar,
  SegmentedControl,
  ListRow,
  SkeletonList,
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
  if (text.length <= FIELD_LIMITS.quote) return text;
  // The schema limits UTF-16 code units. Leave a complete final character.
  const prefix = text.slice(0, FIELD_LIMITS.quote - 1);
  return prefix.replace(/[\uD800-\uDBFF]$/u, "") + "…";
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

function messageReference(
  thread: Thread,
  message: Thread["messages"][number],
  label: string,
  document: DocumentRead,
) {
  const first = thread.messages[0]!;
  return {
    thread: true,
    reference: {
      label,
      text: [
        ...selectionPreamble(document, thread.anchor.revision),
        "Comment thread: " + thread.id + " (version " + thread.version + ")",
        ...(thread.anchor.object
          ? ["Object: " + JSON.stringify(thread.anchor.object)]
          : []),
        ...(thread.anchor.quote
          ? ["Quoted then: " + JSON.stringify(thread.anchor.quote)]
          : []),
        ...(message.id !== first.id
          ? ["Original comment " + first.id + ": " + JSON.stringify(first.body)]
          : []),
        "Selected message " + message.id + ": " + JSON.stringify(message.body),
        ...(message.revision
          ? ["Revision cited in this message: " + message.revision]
          : []),
        "Read the exact thread with deliverables_list_threads. If the thread has changed, confirm before proceeding.",
      ].join("\n"),
    },
    target: {
      document: document.document.id,
      revision: thread.anchor.revision,
      object: thread.anchor.object,
    },
  };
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
                  <RecordMeta>{t("comments.resolved")}</RecordMeta>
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
                {handoff.menu(() =>
                  messageReference(thread, message, label, document),
                )}
                {message.revision && (
                  <Button
                    onClick={() =>
                      state.open({
                        id: thread.documentId,
                        revision: message.revision!,
                        changes: true,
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
                      if (value)
                        setReply((current) =>
                          current === reply ? "" : current,
                        );
                    })
                }
              >
                {t("comments.reply")}
              </Button>
              <Button
                disabled={state.blocked}
                onClick={() =>
                  void state
                    .run(
                      thread.status === "open"
                        ? METHODS.resolve
                        : METHODS.reopen,
                      { ...target, expectedVersion: thread.version },
                    )
                    .then((result) => {
                      if (!result) void state.refresh();
                    })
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
        if (value)
          setBody((current) => (current.trim() === captured ? "" : current));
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
          <FormActions label={t("comments.add")}>
            <Button
              disabled={state.blocked || !body.trim()}
              onClick={add}
              variant="ghost"
            >
              {t("comments.add")}
            </Button>
          </FormActions>
          {threads.length > 0 && (
            <Toolbar label={t("comments.filter")}>
              <SegmentedControl
                aria-label={t("comments.filter")}
                value={all}
                onValueChange={setAll}
              >
                <SegmentedControl.Item value={false}>
                  {t("comments.open")}
                </SegmentedControl.Item>
                <SegmentedControl.Item value={true}>
                  {t("comments.all")}
                </SegmentedControl.Item>
              </SegmentedControl>
            </Toolbar>
          )}
          {state.threads?.error !== undefined && (
            <Callout kind="warning">
              {t("annotations.incomplete")}{" "}
              {failureText(state.threads.error, t)}{" "}
              <Button variant="ghost" onClick={() => void state.refresh()}>
                {t("common.refresh")}
              </Button>
            </Callout>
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
          ) : state.threads?.error !== undefined ? null : !state.threads
              ?.value || state.threads.loading ? (
            <SkeletonList label={t("common.loading")} />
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
