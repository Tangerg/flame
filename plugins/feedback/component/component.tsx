import { useEffect, useMemo, useRef, useSyncExternalStore } from "react";
import {
  defineComponent,
  failureText,
  ResultCheck,
  useContextState,
  useTranslator,
  type MessageActionInput,
  type SessionComponentContext,
  type SessionComponentProps,
} from "@flame/component-sdk";
import {
  DialogPresence,
  FormDialog,
  Notice,
  RatingBar,
  RatingEditor,
  useContentVisible,
  useFocusReturn,
} from "@flame/ui";
import { ThumbsUp, ThumbsDown } from "@flame/icons/react";
import { catalogs } from "./catalogs";
import {
  edit,
  MessageRatings,
  sameFeedback,
  type Action,
  type Rating,
} from "./ratings";
import { ratings } from "./ratings.generated";
import { type Review, reviewFeedback } from "./review";

export const RateResponse = defineComponent<
  MessageActionInput,
  unknown,
  SessionComponentContext
>((source) => {
  const responses = new MessageRatings(source.signal);
  return function FeedbackAction({
    context,
    locale,
    input,
  }: SessionComponentProps<MessageActionInput>) {
    const { message, binding } = context;
    const t = useTranslator(catalogs, locale);
    const { openedFrom, finalFocus } = useFocusReturn();
    const reviewButton = useRef<HTMLButtonElement>(null);
    const [editor, setEditor] = useContextState<Action | Review>(context);
    const reply = useMemo(() => {
      if (!message?.evidenceDigest || message.role !== "assistant") return;
      const { sessionId, historyId, itemId, evidenceDigest: digest } = message;
      return { sessionId, historyId, itemId, digest };
    }, [message]);
    const key = JSON.stringify([
      reply,
      binding?.installationId,
      binding?.contributionId,
    ]);
    const state = useSyncExternalStore(responses.subscribe, () =>
      responses.read(key),
    );
    const visible = useContentVisible();
    const count =
      visible && !editor && !state.busy ? input?.annotationCount : undefined;
    useEffect(() => {
      if (!count || count === "0" || !binding || !reply) return;
      let stop: (() => void) | undefined;
      const frame = requestAnimationFrame(() => {
        stop = responses.observe(key, context, binding, reply, count);
      });
      return () => {
        cancelAnimationFrame(frame);
        stop?.();
      };
    }, [key, context, binding, reply, count]);
    if (!reply || !binding) return null;
    const target = reply;
    const provider = binding;
    const accepted = edit(state.accepted);
    const known =
      !state.unread && (count === "0" || !!state.accepted || !!state.observed);
    const failure = state.failure;
    const unknown = !!failure?.original;
    const comparing = typeof editor === "object" && "mine" in editor;
    const review = comparing ? reviewFeedback(editor, setEditor, t) : undefined;
    const draft = !comparing && typeof editor === "object" ? editor : undefined;
    const refresh = failure?.refresh && failure.action === editor;
    const locked = unknown || refresh;
    const unchanged = draft && sameFeedback(accepted, draft);
    const options = [
      { value: ratings.positive, label: t("good"), icon: ThumbsUp },
      { value: ratings.negative, label: t("poor"), icon: ThumbsDown },
    ];

    function editorLabel() {
      if (unknown) return t("common.checkResult");
      if (state.unread) return t("unread");
      if (!known) return t("review");
      return t(accepted.text ? "editNote" : "addNote");
    }

    function submitLabel() {
      if (review) return t("continue");
      if (refresh) return t("common.refresh");
      if (unknown) return t("common.checkResult");
      return draft ? t("common.save") : t("common.retry");
    }

    async function perform(action: Action) {
      const result = await responses.perform(
        key,
        context,
        provider,
        target,
        action,
        input?.annotationCount,
      );
      if (!result) return;
      if (result.compare) {
        setEditor({
          mine: result.compare,
          current: edit(result.accepted),
          choices: {},
        });
      } else if (result.failure) {
        setEditor(result.failure.action);
      } else {
        setEditor(action === "edit" ? edit(result.accepted) : undefined);
      }
    }

    function start(button: HTMLElement, action: Rating | "edit") {
      openedFrom(button, reviewButton.current ?? button);
      if (failure?.original) {
        setEditor(failure.action);
      } else {
        void perform(action);
      }
    }

    return (
      <>
        <RatingBar
          label={t("rating")}
          options={options}
          value={known ? accepted.rating : undefined}
          description={state.unread ? t("unread") : undefined}
          loading={!!count && !known && !state.unread}
          readOnly={unknown}
          pendingValue={state.busy === "edit" ? undefined : state.busy}
          onRate={(rating, origin) => start(origin, rating)}
          comment={{
            ref: reviewButton,
            label: editorLabel(),
            state:
              unknown || state.unread
                ? "warning"
                : known && !accepted.text
                  ? "empty"
                  : undefined,
            isPending: state.busy === "edit",
            onOpen: (origin) => start(origin, "edit"),
          }}
        />
        <DialogPresence>
          {editor && (
            <FormDialog
              open
              size={review ? "lg" : "md"}
              title={review?.title ?? t("review")}
              cancelLabel={locked ? t("common.close") : t("common.cancel")}
              submitLabel={submitLabel()}
              feedback={
                failure &&
                failure.action === editor &&
                (unknown ? (
                  <ResultCheck error={failure.cause} t={t} />
                ) : failure.refresh === "changed" ? (
                  <Notice status="warning" title={t("sourceChanged")} />
                ) : (
                  <Notice
                    status="danger"
                    title={draft && !refresh ? t("failed") : t("unread")}
                  >
                    {failureText(failure.cause, t)}
                  </Notice>
                ))
              }
              finalFocus={finalFocus}
              isPending={!!state.busy}
              disabled={
                review
                  ? !review.merged
                  : !locked &&
                    (unchanged ||
                      (draft && !draft.rating && !draft.text.trim()))
              }
              onSubmit={() => {
                if (!comparing) {
                  void perform(editor);
                } else if (review?.merged) {
                  setEditor(review.merged);
                }
              }}
              onClose={() => setEditor(undefined)}
            >
              {review?.fields}
              {draft && (
                <RatingEditor
                  label={t("rating")}
                  options={options}
                  value={draft.rating}
                  onValueChange={(rating) => setEditor({ ...draft, rating })}
                  commentLabel={t("note")}
                  comment={draft.text}
                  onCommentChange={(text) => setEditor({ ...draft, text })}
                  autoFocus
                  isPending={!!state.busy}
                  readOnly={locked}
                />
              )}
            </FormDialog>
          )}
        </DialogPresence>
      </>
    );
  };
});
