import * as stylex from "@stylexjs/stylex";
import { useEffect, useState } from "react";
import { Button, formatDuration, vocab } from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import type { TerminalRun } from "@/features/agent/public/conversation";
import { useAgentInputAvailability, useSubmitChatInput } from "@/features/agent/public/input";
import { isAgentRunFailure } from "@/features/agent/public/run";
import { resendRun } from "@/features/chat/message-actions/public/messageActions";
import { useComposer } from "@/features/composer/public/composer";
import { focusComposer } from "@/features/composer/public/focus";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { settingsPaneForIntent } from "@/features/settings/public/intent";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useLocale, useT } from "@/lib/i18n/index";

const SECOND = 1_000;

function useTimeLeft(until: number): number {
  const [now, setNow] = useState(() => Date.now());
  const left = Math.max(0, until - now);
  useEffect(() => {
    if (left === 0) return;
    const timer = setTimeout(() => setNow(Date.now()), left % SECOND || SECOND);
    return () => clearTimeout(timer);
  }, [left]);
  return left;
}

/** The way on from the Run a conversation stopped at. */
export function RunRecovery({
  sessionId,
  runId,
  run: { outcome, finishedAt, worked },
}: {
  sessionId: string;
  runId: string;
  run: TerminalRun;
}) {
  const t = useT();
  const locale = useLocale();
  const agent = useAgent();
  const composer = useComposer();
  const workspace = useWorkspace();
  const submit = useSubmitChatInput();
  const connected = useRuntimeCommandsAvailable();
  const { messages } = useNotifications();
  const { allowed, reason } = useAgentInputAvailability();
  const [sending, setSending] = useState(false);
  const problem = outcome?.type === "failed" ? outcome.error : undefined;
  const left = useTimeLeft(
    problem?.retryAfterMs && finishedAt ? Date.parse(finishedAt) + problem.retryAfterMs : 0,
  );
  // Before the first reply there is no assistant row to offer Regenerate.
  const stoppedBeforeReply = outcome.type === "canceled" && !worked;
  if (!stoppedBeforeReply && !isAgentRunFailure(outcome)) return null;
  // The same words would stop it again, and a held Session first waits for its user.
  if (problem?.code === "agent_stuck" || reason === "effect_unresolved") return null;

  const goOn = t(
    stoppedBeforeReply
      ? "msgActions.regenerate"
      : worked
        ? "agent.runOutcome.continue"
        : "agent.runOutcome.retry",
  );
  const send = async () => {
    setSending(true);
    focusComposer(composer);
    if (worked) {
      // The conversation itself shows a refused start.
      const text = t("agent.runOutcome.continueMessage");
      await submit(sessionId, [{ kind: "text", text }])?.catch(() => {});
    } else {
      await resendRun(messages, agent, composer, sessionId, runId);
    }
    setSending(false);
  };

  return (
    <>
      {problem?.code === "invalid_credentials" && (
        <Button
          variant="outline"
          size="sm"
          onClick={(event) =>
            openWorkspaceSettingsPane(
              workspace,
              settingsPaneForIntent("model-providers"),
              event.currentTarget,
            )
          }
        >
          {t("agent.runOutcome.checkKey")}
        </Button>
      )}
      <Button
        variant="outline"
        size="sm"
        isPending={sending}
        disabled={left > 0 || !connected || (!allowed && !sending)}
        onClick={() => void send()}
      >
        <span {...stylex.props(vocab.figures)}>
          {left > 0
            ? t("agent.runOutcome.after", {
                action: goOn,
                time: formatDuration(locale, Math.ceil(left / SECOND) * SECOND),
              })
            : goOn}
        </span>
      </Button>
    </>
  );
}
