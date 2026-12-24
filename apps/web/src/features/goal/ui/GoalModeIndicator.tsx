import * as stylex from "@stylexjs/stylex";
import { useEffect, useSyncExternalStore } from "react";
import { Icon } from "@/ui/index";
import { composerControl } from "@/ui/agent/index";
import { ConfirmDialog, DialogPresence, GlyphSwap, Tooltip, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useActiveSessionId, useConversationKey } from "@/features/agent/public/session";
import { GOAL_SLASH_COMMAND } from "@/features/goal/application/goalReadModel";
import { useGoalAccess } from "@/features/goal/public/goals";
import { useComposer } from "@/features/composer/public/composer";
import { parseComposerSlashCommand } from "@/features/composer/public/draft";
import { captureComposerFocus } from "@/features/composer/public/focus";

export function GoalModeIndicator() {
  const sessionId = useActiveSessionId();
  return <SessionGoalModeIndicator key={useConversationKey()} sessionId={sessionId} />;
}

function SessionGoalModeIndicator({ sessionId }: { sessionId: string }) {
  const t = useT();
  const composer = useComposer();
  const owner = useGoalAccess().submissions;
  const readSubmission = () => owner.snapshot(sessionId);
  const snapshot = useSyncExternalStore(owner.subscribe, readSubmission, readSubmission);
  const slash = parseComposerSlashCommand(composer.useText());

  useEffect(
    () => () => {
      owner.cancelReplacement(sessionId);
    },
    [owner, sessionId],
  );

  if (slash?.command !== GOAL_SLASH_COMMAND) return null;

  return (
    <>
      <Tooltip.Button
        data-composer-goal=""
        type="button"
        aria-label={t("goal.mode.clear")}
        disabled={snapshot?.phase === "starting"}
        onClick={() => {
          const restoreFocus = captureComposerFocus(composer);
          if (composer.editLeadingSlashCommand(GOAL_SLASH_COMMAND, "remove")) restoreFocus();
        }}
        variant="ghost"
        size="md"
        {...stylex.props(composerControl.base)}
      >
        <GlyphSwap
          rest={
            <Icon name="target" size="composer" className={stylex.props(vocab.hold).className} />
          }
          hover={<Icon name="x" size="composer" className={stylex.props(vocab.hold).className} />}
        />
        <span>{t("goal.mode.label")}</span>
      </Tooltip.Button>
      <DialogPresence>
        {snapshot?.phase === "confirming" && (
          <ConfirmDialog
            open
            title={t("goal.replace.title")}
            description={t("goal.replace.body", { objective: snapshot.replacedObjective })}
            confirmLabel={t("goal.replace.confirm")}
            cancelLabel={t("common.cancel")}
            destructive
            onConfirm={() => owner.confirmReplacement(sessionId)}
            onCancel={() => owner.cancelReplacement(sessionId)}
          />
        )}
      </DialogPresence>
    </>
  );
}
