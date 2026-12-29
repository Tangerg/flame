import { NoticeTray } from "@flame/ui";
import { useUnansweredInput, type UnansweredInput } from "@/features/agent/public/input";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useT } from "@/lib/i18n/index";

// The conversation above shows the message itself.
const NOTICE = {
  start: { notRecorded: "agent.opening.unsent", unknown: "agent.command.unknown" },
  respond: { notRecorded: "agent.opening.answerUnsent", unknown: "agent.opening.answer" },
} as const satisfies Record<
  UnansweredInput["operation"],
  Record<UnansweredInput["receipt"], string>
>;

export function UnansweredInputRows() {
  const t = useT();
  const composer = useComposer();
  const sessionId = useActiveSessionId();
  const sendAgain = async (input: UnansweredInput) => {
    const restore = composer.captureDraftRecovery(sessionId);
    const refused = await input.sendAgain();
    if (refused.length) restore(refused);
  };
  const notices = useUnansweredInput().map((input) => ({
    id: input.idempotencyKey,
    action: { label: t("agent.command.retry"), onClick: () => void sendAgain(input) },
    message: t(NOTICE[input.operation][input.receipt]),
  }));
  return <NoticeTray.List key={sessionId} items={notices} />;
}
