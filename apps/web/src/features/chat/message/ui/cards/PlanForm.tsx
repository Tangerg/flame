import * as stylex from "@stylexjs/stylex";
import { useEffect, useEffectEvent, useId } from "react";
import { DecisionBar, RequestCard, Steps } from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { useRequestState, useShownRequest } from "@/features/agent/public/hitl";
import { useDraftWords, type WordsPlace } from "@/features/chat/message/application/draftWords";
import { useRequestAnswer } from "@/features/chat/message/application/questionRequest";
import { useComposer } from "@/features/composer/public/composer";
import { useT } from "@/lib/i18n/index";
import { retainDraftFocus } from "@/ui/agent/index";
import { RequestText } from "./RequestControls";
import type { RequestFormProps } from "./requestFormProps";

interface Revision {
  place?: WordsPlace;
  /** What should change. Empty while its field on the card is open. */
  changes?: string;
}

/** A plan that waits for the go-ahead. */
export function PlanForm({ request, asker, note, handle }: RequestFormProps<"planReview">) {
  const t = useT();
  const promptId = useId();
  const composer = useComposer();
  const { isPending, isSettled, disabled, submit } = useRequestAnswer(request);
  const [revision, setRevision] = useRequestState<Revision>(request, () => ({}));
  const { place, changes } = revision;
  const { words, clear } = useDraftWords({
    request,
    place,
    given: isPending || disabled ? undefined : changes,
    onPlace: (next) => setRevision({ ...revision, place: next }),
    onReturn: () => setRevision({ place }),
  });
  const isInDraft = words !== undefined;
  const isRevising = !isInDraft && changes !== undefined;
  const reason = (isInDraft ? words : (changes ?? "")).trim();

  function requestChanges() {
    if (disabled || !reason || !submit({ decision: "requestChanges", reason })) return;
    if (!isInDraft) return;
    clear();
    setRevision({ place, changes: words });
  }

  const shown = useShownRequest();
  const take = useEffectEvent(() => {
    if (isPending) return false;
    requestChanges();
    return true;
  });
  const writesInDraft = isInDraft && !isSettled;
  useEffect(
    () =>
      shown.register(request.id, {
        words: writesInDraft ? { use: "changes", take } : undefined,
      }),
    [shown, request.id, writesInDraft],
  );

  return (
    <RequestCard
      questionId={promptId}
      question={t("plan.review.title")}
      description={asker}
      note={note}
      isFoldable
      handle={handle}
      focusAnswer={isInDraft ? composer.focus : undefined}
      pendingLabel={isPending ? t("common.loading") : undefined}
      answers={
        isRevising ? (
          <>
            <DecisionBar.Action variant="outline" onClick={() => setRevision({ place })}>
              {t("common.cancel")}
            </DecisionBar.Action>
            <DecisionBar.Action
              variant="primary"
              disabled={disabled || !reason}
              onClick={requestChanges}
            >
              {t("plan.review.submit")}
            </DecisionBar.Action>
          </>
        ) : (
          <>
            <DecisionBar.Action
              variant="ghost"
              disabled={disabled}
              onMouseDown={retainDraftFocus}
              onClick={() => submit({ decision: "rejectPlan" })}
            >
              {t("plan.review.reject")}
            </DecisionBar.Action>
            {!isInDraft && (
              <DecisionBar.Action
                variant="outline"
                disabled={disabled}
                onClick={() => setRevision({ place, changes: "" })}
              >
                {t("plan.review.revise")}
              </DecisionBar.Action>
            )}
            <DecisionBar.Action
              variant="primary"
              disabled={disabled}
              onMouseDown={retainDraftFocus}
              onClick={() => submit({ decision: "approvePlan" })}
            >
              {t("plan.review.approve")}
            </DecisionBar.Action>
          </>
        )
      }
    >
      <Steps
        resting
        items={request.options.plan.steps}
        statusLabel={(status) => t(`taskOverview.step.${status}`)}
        {...stylex.props(typeStep.uiMd)}
      />
      {isRevising && (
        <RequestText
          autoFocus
          disabled={disabled}
          label={t("plan.review.changes")}
          placeholder={t("plan.review.changes")}
          value={changes}
          onChange={(next) => setRevision({ place, changes: next })}
        />
      )}
    </RequestCard>
  );
}
