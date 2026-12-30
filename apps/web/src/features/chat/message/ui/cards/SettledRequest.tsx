import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import type { AnswerDecision } from "@flame/runtime-client/wire";
import { ActivityLine, Steps } from "@flame/ui";
import { color, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";
import type { QuestionBody } from "@/features/agent/public/contentBlock";
import { answerWords } from "@/features/agent/public/messagePresentation";
import { useT, type MessageKey } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";

const styles = stylex.create({
  content: { display: "flex", flexDirection: "column", gap: space.s3 },
  exchange: { display: "flex", flexDirection: "column", gap: space.s1 },
  asked: {
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
    color: color.muted,
  },
  answer: {
    whiteSpace: "pre-wrap",
    overflowWrap: "break-word",
    lineHeight: leading.body,
    color: color.foregroundFaint,
  },
});

const DECIDED: Partial<Record<AnswerDecision, MessageKey>> = {
  approvePlan: "plan.review.settled.approvePlan",
  requestChanges: "plan.review.settled.requestChanges",
  rejectPlan: "plan.review.settled.rejectPlan",
};

/** What was asked and answered. A request that still waits is not in the conversation yet. */
export function SettledRequest({ body }: { body: QuestionBody }) {
  return body.type === "planReview" ? <SettledPlan {...body} /> : <SettledQuestion {...body} />;
}

function SettledQuestion({ fields, resolution }: Extract<QuestionBody, { type: "question" }>) {
  const t = useT();
  const values = resolution?.values;
  return (
    <ActivityLine
      icon={iconGlyph("question")}
      label={
        values
          ? t("question.settled.question", { count: fields.length })
          : t("question.settled.dismissed")
      }
    >
      <div {...stylex.props(styles.content)}>
        {fields.map((field, index) => (
          <div key={index} {...stylex.props(styles.exchange)}>
            <div {...stylex.props(styles.asked, typeStep.uiSm)}>{field.prompt}</div>
            {values && (
              <Answer>{answerWords(values[index]!) || t("question.settled.noAnswer")}</Answer>
            )}
          </div>
        ))}
      </div>
    </ActivityLine>
  );
}

function SettledPlan({ plan, resolution }: Extract<QuestionBody, { type: "planReview" }>) {
  const t = useT();
  const decided = resolution?.decision && DECIDED[resolution.decision];
  return (
    <ActivityLine
      icon={iconGlyph("list-checks")}
      label={t(decided ?? "question.settled.dismissed")}
    >
      <div {...stylex.props(styles.content)}>
        <Steps
          resting
          items={plan.steps}
          statusLabel={(status) => t(`taskOverview.step.${status}`)}
          {...stylex.props(typeStep.uiMd)}
        />
        {resolution?.reason && <Answer>{resolution.reason}</Answer>}
      </div>
    </ActivityLine>
  );
}

function Answer({ children }: { children: ReactNode }) {
  return (
    <div data-settled-answer="" {...stylex.props(styles.answer, typeStep.uiSm)}>
      {children}
    </div>
  );
}
