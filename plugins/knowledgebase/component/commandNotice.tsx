import type { Translate } from "@flame/component-sdk";
import { Notice } from "@flame/ui";
import { refusalText } from "./refusals";
import type { CommandState } from "./useCommand";

/** What became of the last command, unless the view already shows it. */
export function CommandNotice({
  command: { error, unanswered, checking, check },
  explain = refusalText,
  t,
}: {
  command: Pick<CommandState, "error" | "unanswered" | "checking" | "check">;
  /** Says why in the words of the form that sent it. */
  explain?(error: unknown, t: Translate): string;
  t: Translate;
}) {
  if (unanswered)
    return (
      <Notice
        status="warning"
        title={t("common.commandUnknown")}
        action={{
          label: t("common.checkResult"),
          onClick: () => void check(),
          isPending: checking,
        }}
      >
        {error !== undefined && explain(error, t)}
      </Notice>
    );
  return (
    error !== undefined && <Notice status="danger">{explain(error, t)}</Notice>
  );
}
