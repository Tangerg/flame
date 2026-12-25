import type { Translate } from "@flame/component-sdk";
import { Notice } from "@flame/ui";
import { refusalText } from "./refusals";
import type { Command } from "./useCommand";

/** What became of the last command, unless the view already shows it. */
export function CommandNotice({
  command: { error, unanswered, unconfirmed, checking, check },
  t,
}: {
  command: Command;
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
        {error !== undefined && !unconfirmed && refusalText(error, t)}
      </Notice>
    );
  return (
    error !== undefined && (
      <Notice status="danger">{refusalText(error, t)}</Notice>
    )
  );
}
