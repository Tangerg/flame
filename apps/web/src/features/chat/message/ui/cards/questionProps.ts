import type { Request } from "@flame/runtime-client/wire";
import type { RequestCardProps } from "@flame/ui";
import type { QuestionBody } from "@/features/agent/public/contentBlock";

export interface QuestionProps<Type extends QuestionBody["type"] = QuestionBody["type"]> {
  body: Extract<QuestionBody, { type: Type }>;
  request: Request | undefined;
  disclosure?: RequestCardProps["disclosure"];
}
