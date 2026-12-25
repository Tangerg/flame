import type { Translate } from "@flame/component-sdk";
import { Notice } from "@flame/ui";
import { refusalText } from "./refusals";
import type { Command } from "./useCommand";

/** What became of the last command, unless the view already shows it. */
export function CommandNotice({
  commands,
  agent,
  t,
}: {
  commands: readonly Command[];
  agent: string;
  t: Translate;
}) {
  const command = commands.find(
    ({ error, unanswered }) => unanswered || error !== undefined,
  );
  if (!command) return null;
  const { error, unanswered, unconfirmed, checking, check } = command;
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
        {error !== undefined && !unconfirmed && refusalText(error, t, agent)}
      </Notice>
    );
  return <Notice status="danger">{refusalText(error, t, agent)}</Notice>;
}
