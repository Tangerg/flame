import { PlanReview } from "./PlanReview";
import { Questions } from "./Questions";
import type { Request } from "@flame/runtime-client/wire";
import type { RequestCardProps } from "@flame/ui";
import type { QuestionBody } from "@/features/agent/public/contentBlock";

export interface QuestionProps<Type extends QuestionBody["type"] = QuestionBody["type"]> {
  body: Extract<QuestionBody, { type: Type }>;
  request: Request | undefined;
  disclosure?: RequestCardProps["disclosure"];
}

export function QuestionCard({ body, ...props }: QuestionProps) {
  return body.type === "planReview" ? (
    <PlanReview body={body} {...props} />
  ) : (
    <Questions body={body} {...props} />
  );
}
