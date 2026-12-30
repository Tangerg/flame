import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import { DecisionBar, RequestCard, Steps } from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { useRequestAnswer } from "@/features/chat/message/application/questionRequest";
import { useT } from "@/lib/i18n/index";
import { RequestText } from "./RequestControls";
import type { RequestFormProps } from "./requestFormProps";

/** A plan that waits for the go-ahead. */
export function PlanForm({ request, asker, note, handle }: RequestFormProps<"planReview">) {
  const t = useT();
  const promptId = useId();
  const { pending, submit, ...controls } = useRequestAnswer(request);
  const [isRevising, setRevising] = useState(false);
  const [changes, setChanges] = useState("");
  const isHeld = controls.disabled || controls.readOnly;
  const reason = changes.trim();
  return (
    <RequestCard
      questionId={promptId}
      question={t("plan.review.title")}
      description={asker}
      note={note}
      isFoldable
      handle={handle}
      pendingLabel={pending ? t("common.loading") : undefined}
      answers={
        isRevising ? (
          <>
            <DecisionBar.Action variant="outline" onClick={() => setRevising(false)}>
              {t("common.cancel")}
            </DecisionBar.Action>
            <DecisionBar.Action
              variant="primary"
              disabled={isHeld || !reason}
              onClick={() => submit({ decision: "requestChanges", reason })}
            >
              {t("plan.review.submit")}
            </DecisionBar.Action>
          </>
        ) : (
          <>
            <DecisionBar.Action
              variant="ghost"
              disabled={isHeld}
              onClick={() => submit({ decision: "rejectPlan" })}
            >
              {t("plan.review.reject")}
            </DecisionBar.Action>
            <DecisionBar.Action
              variant="outline"
              disabled={isHeld}
              onClick={() => setRevising(true)}
            >
              {t("plan.review.revise")}
            </DecisionBar.Action>
            <DecisionBar.Action
              variant="primary"
              disabled={isHeld}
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
          {...controls}
          autoFocus
          label={t("plan.review.changes")}
          placeholder={t("plan.review.changes")}
          value={changes}
          onChange={setChanges}
        />
      )}
    </RequestCard>
  );
}
