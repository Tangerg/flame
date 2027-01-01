import type { Request } from "@flame/runtime-client/wire";
import { ApprovalForm } from "./ApprovalForm";
import { ConsentForm } from "./ConsentForm";
import { PlanForm } from "./PlanForm";
import { QuestionForm } from "./QuestionForm";
import type { RequestFormProps } from "./requestFormProps";

/** The form that answers a request. */
export function RequestForm({
  request,
  ...props
}: Omit<RequestFormProps, "request"> & { request: Request }) {
  switch (request.kind) {
    case "approval":
      return <ApprovalForm request={request} {...props} />;
    case "question":
      return request.options.fields.length > 0 ? (
        <QuestionForm request={request} {...props} />
      ) : (
        <ConsentForm request={request} {...props} />
      );
    case "planReview":
      return <PlanForm request={request} {...props} />;
    case "unavailable":
      return null;
  }
}
