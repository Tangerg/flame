import {
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  bequeathFocus,
  CommentThread,
  Form,
  Notice,
  Disclosure,
  FormActions,
  FormField,
  formatMoment,
  handoffFocus,
  Metadata,
  RecordGroup,
  RecordMeta,
  TextArea,
  Toolbar,
  SegmentedControl,
  SkeletonList,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { FIELD_LIMITS, LIMITS } from "../contracts/limits";
import { selectionPreamble, type LiveState, useHandoff } from "./live";
import type { DocumentRead, Thread } from "./types";

export type CommentTarget = { object: string; quote: string; label: string };

function excerpt(text: string, limit: number): string {
  if (text.length <= limit) return text;
  const prefix = text.slice(0, limit - 1);
  return prefix.replace(/[\uD800-\uDBFF]$/u, "") + "…";
}

function commentLocation(
  { documentId, anchor }: Thread,
  viewed: DocumentRead["revision"],
  describe: CommentProps["describe"],
  t: Translate,
) {
  const { object, revision } = anchor;
  if (!object)
    return revision === viewed.id
      ? { label: t("comments.document") }
      : {
          label: t("comments.originalRevision"),
          target: { id: documentId, revision },
        };
  const atSource = revision === viewed.id;
  // Word reuses block positions after insertions and deletions.
  const label =
    atSource || viewed.format !== "docx" ? describe?.(object) : undefined;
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

interface CommentProps {
  state: LiveState;
  document: DocumentRead;
  editor?: RefObject<HTMLElement | null>;
  describe?(object: string): string | undefined;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}

function CommentEditor({
  label,
  submit,
  text,
  onChange,
  onSubmit,
  disabled,
  action,
  inputRef,
  auxiliary,
  error,
  t,
}: {
  label: string;
  submit: string;
  text: string;
  onChange(text: string): void;
  onSubmit(body: string): void;
  disabled: boolean;
  action?: ReactNode;
  inputRef?: RefObject<HTMLTextAreaElement | null>;
  auxiliary?: ReactNode;
  error?: string;
  t: Translate;
}) {
  const own = useRef<HTMLTextAreaElement>(null);
  const input = inputRef ?? own;
  const body = text.trim();
  const problem =
    error ??
    (body.length > FIELD_LIMITS.comment
      ? t("comments.tooLong", { max: FIELD_LIMITS.comment })
      : undefined);
  return (
    <Form
      ref={bequeathFocus}
      onSubmit={(event) => {
        event.preventDefault();
        if (!body || disabled || problem) return;
        input.current?.focus({ preventScroll: true });
        onSubmit(body);
      }}
    >
      <FormField label={label} action={action} error={problem}>
        <TextArea
          rows={2}
          ref={input}
          value={text}
          onChange={(event) => onChange(event.target.value)}
        />
      </FormField>
      <FormActions label={t("comments.actions")} auxiliaryAction={auxiliary}>
        <Button type="submit" variant="primary" disabled={disabled || !body}>
          {submit}
        </Button>
      </FormActions>
    </Form>
  );
}

function ThreadEntry({
  state,
  document,
  thread,
  editor,
  describe,
  dateTime,
  t,
}: CommentProps & { thread: Thread }) {
  const handoff = useHandoff(state, t);
  const target = { id: thread.documentId, thread: thread.id };
  const reply = state.comments.get(thread.documentId + "/" + thread.id);
  const locale = dateTime.resolvedOptions().locale;
  const { label, target: location } = commentLocation(
    thread,
    document.revision,
    describe,
    t,
  );
  const resolved = thread.status === "resolved";
  const full = thread.messages.length >= LIMITS.threadMessages;
  const quote = thread.anchor.quote;
  const quotedInTitle =
    quote &&
    thread.anchor.revision === document.revision.id &&
    (document.revision.format === "docx" ||
      document.revision.format === "pptx") &&
    label.includes(quote);
  const actions = (
    <>
      <Button
        type="button"
        disabled={state.blocked}
        onClick={() =>
          void state
            .run(resolved ? METHODS.reopen : METHODS.resolve, {
              ...target,
              expectedVersion: thread.version,
            })
            .then((result) => {
              if (!result) state.refresh();
            })
        }
        variant="ghost"
      >
        {t(resolved ? "comments.reopen" : "comments.resolve")}
      </Button>
      {location && (
        <Button
          type="button"
          onClick={(event) => {
            if ("object" in location)
              handoffFocus(event.currentTarget, editor?.current);
            state.open(location);
          }}
          variant="ghost"
        >
          {t("comments.locate")}
        </Button>
      )}
    </>
  );
  return (
    <CommentThread
      subject={label}
      defaultOpen={!!reply.draft}
      status={
        (resolved || reply.draft) && (
          <RecordMeta>
            {resolved && <span>{t("comments.resolved")}</span>}
            {reply.draft && <span>{t("draft.title")}</span>}
          </RecordMeta>
        )
      }
      quote={
        quote &&
        !quotedInTitle && (
          <>
            {t("comments.quote")} <bdi>{quote}</bdi>
          </>
        )
      }
      messages={thread.messages.map((message) => ({
        id: message.id,
        author: t(`comments.author.${message.author.origin}`),
        time: (
          <time dateTime={message.createdAt}>
            {formatMoment(locale, message.createdAt) || message.createdAt}
          </time>
        ),
        text: message.body,
        actions: (
          <>
            {message.revision && (
              <Button
                variant="ghost"
                onClick={() =>
                  state.open({
                    id: thread.documentId,
                    revision: message.revision!,
                    changes: true,
                  })
                }
              >
                {t("comments.revision", { id: message.revision.slice(0, 12) })}
              </Button>
            )}
            {handoff.menu(() =>
              messageReference(thread, message, label, document),
            )}
          </>
        ),
      }))}
    >
      {handoff.status}
      {full && !reply.draft ? (
        <>
          <Metadata>{t("comments.full")}</Metadata>
          <Toolbar label={t("comments.actions")}>{actions}</Toolbar>
        </>
      ) : (
        <CommentEditor
          t={t}
          text={reply.draft?.text ?? ""}
          label={t("comments.reply")}
          submit={t("comments.reply")}
          disabled={state.blocked || full}
          error={full ? t("comments.full") : undefined}
          auxiliary={actions}
          onChange={(text) =>
            reply.edit(
              text ? { text, revision: thread.anchor.revision } : undefined,
            )
          }
          onSubmit={(body) =>
            void state.run(
              METHODS.reply,
              { ...target, body },
              undefined,
              reply.submitted,
            )
          }
        />
      )}
    </CommentThread>
  );
}

function NewComment({
  state,
  document,
  selection,
  describe,
  input,
  onSaved,
  t,
}: CommentProps & {
  selection?: CommentTarget;
  input: RefObject<HTMLTextAreaElement | null>;
  onSaved(): void;
}) {
  const id = document.document.id;
  const entry = state.comments.get(id);
  const draft = entry.draft;
  const current = {
    revision: document.revision.id,
    ...(selection && {
      object: selection.object,
      quote: excerpt(selection.quote, FIELD_LIMITS.quote),
    }),
  };
  const anchor = draft
    ? {
        revision: draft.revision,
        object: draft.object,
        quote: draft.quote,
      }
    : current;
  const elsewhere = anchor.revision !== current.revision;
  const moved = elsewhere || anchor.object !== current.object;
  useLayoutEffect(() => {
    const field = input.current;
    if (field && field.ownerDocument.activeElement === field)
      field.scrollIntoView({ block: "nearest" });
  }, [elsewhere, input]);
  const label = anchor.object
    ? (!moved && selection?.label) ||
      (!elsewhere && describe?.(anchor.object)) ||
      (anchor.quote && excerpt(anchor.quote, 80)) ||
      t("comments.originalRevision")
    : undefined;
  return (
    <>
      {elsewhere && (
        <Notice
          status="warning"
          action={{
            label: t("draft.openDraft"),
            onClick: () => {
              input.current?.focus();
              state.open({ id, revision: anchor.revision });
            },
          }}
        >
          {t("draft.elsewhere")}
        </Notice>
      )}
      <CommentEditor
        inputRef={input}
        t={t}
        text={draft?.text ?? ""}
        label={
          label ? t("comments.on", { target: label }) : t("comments.onDocument")
        }
        submit={t("comments.add")}
        disabled={state.blocked || elsewhere}
        action={
          draft &&
          moved && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                entry.edit({ ...current, text: draft.text });
                input.current?.focus();
              }}
            >
              {t(selection ? "comments.useSelection" : "comments.useDocument")}
            </Button>
          )
        }
        onChange={(text) => entry.edit(text ? { ...anchor, text } : undefined)}
        onSubmit={(body) =>
          void state.run(
            METHODS.comment,
            { id, ...anchor, body },
            onSaved,
            entry.submitted,
          )
        }
      />
    </>
  );
}

export function Comments(props: CommentProps & { selection?: CommentTarget }) {
  const { state, t, document } = props;
  const threads = state.threads?.value?.entries ?? [];
  const id = document.document.id;
  const draft = state.comments.get(id).draft;
  const input = useRef<HTMLTextAreaElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const [adding, setAdding] = useState(!!draft);
  if (!adding && draft && !threads.length) setAdding(true);
  const writing = adding || threads.length === 0;
  useLayoutEffect(() => {
    if (adding && toggle.current) handoffFocus(toggle.current, input.current);
  }, [adding]);
  const [all, setAll] = useState<boolean>();
  if (all === undefined && state.threads?.value)
    setAll(
      threads.some(
        (thread) =>
          thread.status === "resolved" &&
          state.comments.get(id + "/" + thread.id).draft,
      ),
    );
  const open = threads.filter((thread) => thread.status === "open");
  const shown = all ? threads : open;
  return (
    <Disclosure
      tabIndex={-1}
      aria-label={t("comments.title")}
      defaultOpen={state.comments.hasDraft(id)}
      summary={
        open.length
          ? t("comments.titleOpen", { count: open.length })
          : t("comments.title")
      }
    >
      {threads.length > 0 && (
        <Toolbar
          label={t("comments.filter")}
          actions={
            <Button
              ref={toggle}
              variant="ghost"
              size="sm"
              aria-expanded={adding}
              onClick={() => setAdding(!adding)}
            >
              {t(
                adding
                  ? "common.close"
                  : draft
                    ? "comments.continue"
                    : "comments.add",
              )}
            </Button>
          }
        >
          <SegmentedControl
            aria-label={t("comments.filter")}
            value={!!all}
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
      {writing && (
        <NewComment
          {...props}
          input={input}
          onSaved={() => {
            const field = input.current;
            if (field && field.value === draft?.text) {
              handoffFocus(field, toggle.current);
              setAdding(false);
            }
          }}
        />
      )}
      {state.threads?.error !== undefined && (
        <Notice
          status="warning"
          title={t("annotations.incomplete")}
          action={{
            label: t("common.retry"),
            onClick: state.refresh,
            isPending: state.threads.loading,
          }}
        >
          {failureText(state.threads.error, t)}
        </Notice>
      )}
      {shown.length ? (
        <RecordGroup variant="list" aria-label={t("comments.title")}>
          {shown.map((thread) => (
            <ThreadEntry key={thread.id} {...props} thread={thread} />
          ))}
        </RecordGroup>
      ) : state.threads?.error !== undefined ? null : !state.threads?.value ||
        state.threads.loading ? (
        <SkeletonList label={t("common.loading")} />
      ) : (
        <Metadata>
          {t(threads.length ? "comments.noneOpen" : "comments.none")}
        </Metadata>
      )}
    </Disclosure>
  );
}
