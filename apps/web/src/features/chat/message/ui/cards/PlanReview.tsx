import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import type { AnswerDecision, PlanStep } from "@flame/runtime-client/wire";
import { ChoiceList, RequestCard, Steps } from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { type AnswerContent } from "@/features/agent/public/hitl";
import { useRequestAnswer } from "@/features/chat/message/application/questionRequest";
import { useT, type MessageKey } from "@/lib/i18n/index";
import type { QuestionProps } from "./questionProps";
import { RequestText } from "./RequestControls";
import { SettledAnswer, SettledRequest } from "./SettledRequest";

const styles = stylex.create({ reviewed: { paddingBlockEnd: space.s4 } });

const CHOICES = [
  { value: "approvePlan", label: "plan.review.approve" },
  { value: "requestChanges", label: "plan.review.revise" },
  { value: "rejectPlan", label: "plan.review.reject" },
] as const;

const SETTLED: Partial<Record<AnswerDecision, MessageKey>> = {
  approvePlan: "plan.review.settled.approvePlan",
  requestChanges: "plan.review.settled.requestChanges",
  rejectPlan: "plan.review.settled.rejectPlan",
};

type PlanDecision = (typeof CHOICES)[number]["value"];

function planAnswer(
  decision: PlanDecision | undefined,
  changes: string,
): AnswerContent | undefined {
  if (decision !== "requestChanges") return decision && { decision };
  const reason = changes.trim();
  return reason ? { decision, reason } : undefined;
}

export function PlanReview({
  body: { plan, resolution },
  request,
  disclosure,
}: QuestionProps<"planReview">) {
  const t = useT();
  const promptId = useId();
  const { pending, submit, ...controls } = useRequestAnswer(request);
  const [decision, setDecision] = useState<PlanDecision>();
  const [changes, setChanges] = useState("");
  if (resolution)
    return (
      <SettledRequest
        icon="list-checks"
        label={t(
          (resolution.decision && SETTLED[resolution.decision]) ?? "question.settled.dismissed",
        )}
      >
        <PlanSteps steps={plan.steps} />
        {resolution.reason && <SettledAnswer>{resolution.reason}</SettledAnswer>}
      </SettledRequest>
    );

  const answer = planAnswer(decision, changes);
  return (
    <RequestCard
      questionId={promptId}
      question={t("plan.review.title")}
      disclosure={disclosure}
      pendingLabel={pending ? t("common.loading") : undefined}
      answers={
        <RequestCard.Action
          variant="primary"
          disabled={controls.disabled || controls.readOnly || !answer}
          onClick={() => answer && submit(answer)}
        >
          {t("plan.review.submit")}
        </RequestCard.Action>
      }
    >
      <div {...stylex.props(styles.reviewed)}>
        <PlanSteps steps={plan.steps} />
      </div>
      <ChoiceList
        numbered
        disabled={controls.disabled}
        pending={controls.readOnly}
        aria-labelledby={promptId}
        options={CHOICES.map(({ value, label }) => ({ value, label: t(label) }))}
        value={decision ? [decision] : []}
        onValueChange={([chosen]) => setDecision(chosen)}
      />
      {decision === "requestChanges" && (
        <RequestText
          {...controls}
          label={t("plan.review.changes")}
          placeholder={t("plan.review.changes")}
          value={changes}
          onChange={setChanges}
        />
      )}
    </RequestCard>
  );
}

function PlanSteps({ steps }: { steps: readonly PlanStep[] }) {
  const t = useT();
  return (
    <Steps resting {...stylex.props(typeStep.uiMd)}>
      {steps.map(({ id, status, description }) => (
        <Steps.Item key={id} status={status} label={t(`taskOverview.step.${status}`)}>
          {description}
        </Steps.Item>
      ))}
    </Steps>
  );
}
