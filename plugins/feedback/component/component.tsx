import { useRef, useSyncExternalStore } from "react";
import {
  defineComponent,
  failureText,
  ResultCheck,
  useContextState,
  useTranslator,
  type SessionComponentContext,
  type SessionComponentProps,
} from "@flame/component-sdk";
import {
  caretToEnd,
  DialogPresence,
  FormDialog,
  FormField,
  Icon,
  Notice,
  RecordSummary,
  TextArea,
  ToggleButton,
  ToggleButtonGroup,
  Tooltip,
  useFocusReturn,
} from "@flame/ui";
import { color, layout, surface } from "@flame/ui/tokens.stylex";
import {
  Message,
  MessagePlus,
  MessageAlert,
  ThumbsUp,
  ThumbsDown,
} from "@flame/icons/react";
import { catalogs } from "./catalogs";
import { edit, MessageRatings, type Action, type Rating } from "./ratings";
import { ratings } from "./ratings.generated";
import { type Review, reviewFeedback } from "./review";

export const RateResponse = defineComponent<
  unknown,
  unknown,
  SessionComponentContext
>((source) => {
  const responses = new MessageRatings(source.signal);
  return function FeedbackAction({ context, locale }: SessionComponentProps) {
    const { message, binding } = context;
    const t = useTranslator(catalogs, locale);
    const { openedFrom, finalFocus } = useFocusReturn();
    const reviewButton = useRef<HTMLButtonElement>(null);
    const [editor, setEditor] = useContextState<Action | Review>(context);
    const key = JSON.stringify([
      message?.sessionId,
      message?.historyId,
      message?.evidenceDigest,
      binding?.installationId,
      binding?.contributionId,
      message?.itemId,
    ]);
    const state = useSyncExternalStore(responses.subscribe, () =>
      responses.read(key),
    );
    if (!message?.evidenceDigest || message.role !== "assistant" || !binding)
      return null;
    const { sessionId, historyId, itemId, evidenceDigest: digest } = message;
    const target = { sessionId, historyId, itemId, digest };
    const provider = binding;
    const accepted = edit(state.accepted);
    const failure = state.failure;
    const unknown = !!failure?.original;
    const comparing = typeof editor === "object" && "mine" in editor;
    const review = comparing ? reviewFeedback(editor, setEditor, t) : undefined;
    const draft = !comparing && typeof editor === "object" ? editor : undefined;
    const refresh = failure?.refresh && failure.action === editor;
    const locked = unknown || refresh;
    const unchanged =
      draft && accepted.text === draft.text && accepted.rating === draft.rating;
    const options = [
      { value: ratings.positive, label: t("good"), icon: ThumbsUp },
      { value: ratings.negative, label: t("poor"), icon: ThumbsDown },
    ];
    const selectedRating = options.find(({ value }) => value === draft?.rating);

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
      );
      if (!result) return;
      if (result.compare)
        setEditor({
          mine: result.compare,
          current: edit(result.accepted),
          choices: {},
        });
      else if (result.failure) setEditor(result.failure.action);
      else setEditor(action === "edit" ? edit(result.accepted) : undefined);
    }

    function start(button: HTMLElement, action: Rating | "edit") {
      openedFrom(button, reviewButton.current ?? button);
      if (failure?.original) setEditor(failure.action);
      else void perform(action);
    }

    return (
      <>
        {options.map(({ value, label, icon }) => {
          const selected = accepted.rating === value;
          return (
            <Tooltip.Button
              key={value}
              aria-label={label}
              aria-pressed={selected}
              variant="ghost"
              size="sm"
              isIconOnly
              style={
                selected
                  ? {
                      backgroundColor: surface.accentSoft,
                      color: color.accentSoftForeground,
                    }
                  : undefined
              }
              disabled={unknown || !!state.busy}
              isPending={state.busy === value}
              onClick={(event) => start(event.currentTarget, value)}
            >
              <Icon glyph={icon} />
            </Tooltip.Button>
          );
        })}
        <Tooltip.Button
          ref={reviewButton}
          aria-label={
            unknown
              ? t("common.checkResult")
              : t(accepted.text ? "editNote" : "addNote")
          }
          aria-haspopup="dialog"
          size="sm"
          isIconOnly
          variant="ghost"
          disabled={!!state.busy}
          isPending={state.busy === "edit" && !editor}
          onClick={(event) => start(event.currentTarget, "edit")}
        >
          <Icon
            glyph={
              unknown ? MessageAlert : accepted.text ? Message : MessagePlus
            }
            style={{ color: unknown ? color.warningSoftForeground : undefined }}
          />
        </Tooltip.Button>
        <DialogPresence>
          {editor && (
            <FormDialog
              open
              title={review ? t("changed") : t("review")}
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
                if (!comparing) void perform(editor);
                else if (review?.merged) setEditor(review.merged);
              }}
              onClose={() => setEditor(undefined)}
            >
              {review?.fields}
              {draft && (
                <div style={{ display: "grid", gap: layout.fieldGap }}>
                  {locked ? (
                    selectedRating && (
                      <RecordSummary
                        title={selectedRating.label}
                        icon={selectedRating.icon}
                      />
                    )
                  ) : (
                    <ToggleButtonGroup<Rating>
                      aria-label={t("rating")}
                      value={draft.rating ? [draft.rating] : []}
                      disabled={!!state.busy}
                      onValueChange={([rating]) =>
                        setEditor({ ...draft, rating })
                      }
                    >
                      {options.map(({ value, label, icon }) => (
                        <ToggleButton key={value} value={value}>
                          <Icon glyph={icon} />
                          {label}
                        </ToggleButton>
                      ))}
                    </ToggleButtonGroup>
                  )}
                  {(!locked || draft.text !== "") && (
                    <FormField label={t("note")}>
                      <TextArea
                        ref={caretToEnd}
                        autoFocus
                        value={draft.text}
                        onChange={(event) =>
                          setEditor({ ...draft, text: event.target.value })
                        }
                        rows={4}
                        readOnly={!!state.busy || !!locked}
                        style={{ maxHeight: "46dvh" }}
                      />
                    </FormField>
                  )}
                </div>
              )}
            </FormDialog>
          )}
        </DialogPresence>
      </>
    );
  };
});
