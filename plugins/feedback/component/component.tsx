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
    const [editor, setEditor] = useContextState<Action>(context);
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
    const draft = typeof editor === "object" ? editor : undefined;
    const unchanged =
      draft && accepted.text === draft.text && accepted.rating === draft.rating;
    const options = [
      { value: ratings.positive, label: t("good"), icon: ThumbsUp },
      { value: ratings.negative, label: t("poor"), icon: ThumbsDown },
    ];
    const selectedRating = options.find(({ value }) => value === draft?.rating);

    async function perform(action: Action) {
      const result = await responses.perform(
        key,
        context,
        provider,
        target,
        action,
      );
      if (!result) return;
      if (result.failure) setEditor(result.failure.action);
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
              title={t("review")}
              cancelLabel={unknown ? t("common.close") : t("common.cancel")}
              submitLabel={
                unknown
                  ? t("common.checkResult")
                  : draft
                    ? t("common.save")
                    : t("common.retry")
              }
              feedback={
                failure &&
                failure.action === editor &&
                (unknown ? (
                  <ResultCheck error={failure.cause} t={t} />
                ) : (
                  <Notice
                    status="danger"
                    title={draft ? t("failed") : t("unread")}
                  >
                    {failureText(failure.cause, t)}
                  </Notice>
                ))
              }
              finalFocus={finalFocus}
              isPending={!!state.busy}
              disabled={
                !unknown &&
                (unchanged || (draft && !draft.rating && !draft.text.trim()))
              }
              onSubmit={() => void perform(editor)}
              onClose={() => setEditor(undefined)}
            >
              {draft && (
                <div style={{ display: "grid", gap: layout.fieldGap }}>
                  {unknown ? (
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
                  {(!unknown || draft.text !== "") && (
                    <FormField label={t("note")}>
                      <TextArea
                        autoFocus
                        value={draft.text}
                        onChange={(event) =>
                          setEditor({ ...draft, text: event.target.value })
                        }
                        rows={4}
                        readOnly={!!state.busy || unknown}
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
