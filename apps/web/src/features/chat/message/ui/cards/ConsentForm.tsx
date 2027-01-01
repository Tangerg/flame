import { DecisionBar, RequestCard } from "@flame/ui";
import { useRequestAnswer } from "@/features/chat/message/application/questionRequest";
import { useT } from "@/lib/i18n/index";
import { retainDraftFocus } from "@/ui/agent/index";
import { requestLine } from "./RequestControls";
import type { RequestFormProps } from "./requestFormProps";

/** What an MCP server wants to be accepted. It asks for nothing else. */
export function ConsentForm({ request, asker, note, handle }: RequestFormProps<"question">) {
  const t = useT();
  const { isPending, disabled, submit } = useRequestAnswer(request);
  const { name, message = "" } = request.options.asker!;
  return (
    <RequestCard
      question={message}
      description={requestLine([asker, name])}
      note={note}
      isFoldable
      handle={handle}
      pendingLabel={isPending ? t("common.loading") : undefined}
      answers={
        <>
          <DecisionBar.Action
            variant="outline"
            disabled={disabled}
            onMouseDown={retainDraftFocus}
            onClick={() => submit({ decision: "decline" })}
          >
            {t("question.action.refuse")}
          </DecisionBar.Action>
          <DecisionBar.Action
            variant="primary"
            disabled={disabled}
            onMouseDown={retainDraftFocus}
            onClick={() => submit({ decision: "answer", values: [] })}
          >
            {t("question.action.accept")}
          </DecisionBar.Action>
        </>
      }
    />
  );
}
