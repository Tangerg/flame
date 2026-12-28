import { PlanReview } from "./PlanReview";
import { Questions } from "./Questions";
import type { QuestionProps } from "./questionProps";

export function QuestionCard({ body, ...props }: QuestionProps) {
  return body.type === "planReview" ? (
    <PlanReview body={body} {...props} />
  ) : (
    <Questions body={body} {...props} />
  );
}
