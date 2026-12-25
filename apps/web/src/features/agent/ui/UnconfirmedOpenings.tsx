import * as stylex from "@stylexjs/stylex";
import { Button, vocab } from "@flame/ui";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { type AgentOpeningCommand } from "@/features/agent/application/runtimeGateway";
import { useActiveSessionId } from "@/features/agent/application/session/activeSession";
import { useT } from "@/lib/i18n/index";
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

/** A message or an answer that left this window without word of its arrival. */
export function UnconfirmedOpenings() {
  const t = useT();
  const { view } = useAgentDependencies();
  const sessionId = useActiveSessionId();
  return view.useOpeningCommands().map((command) => {
    const message = sentText(command);
    return (
      <AgentTrayNotice
        key={command.idempotencyKey}
        shown
        mark={<Icon name="alert" size="sm" className={stylex.props(vocab.hold).className} />}
        action={
          // The Runtime takes the same command once, however often it arrives.
          <Button
            size="sm"
            variant="ghost"
            onClick={() => view.getSession(sessionId)?.actions?.retryOpening(command)}
          >
            {t("agent.command.retry")}
          </Button>
        }
      >
        <span title={message}>
          {message
            ? t("agent.opening.message", { message: excerpt(message) })
            : t("agent.opening.answer")}
        </span>
      </AgentTrayNotice>
    );
  });
}

function sentText(command: AgentOpeningCommand): string | undefined {
  return command.input
    ?.map((block) => (block.kind === "text" ? block.text : ""))
    .join(" ")
    .trim();
}

const EXCERPT = 40;

function excerpt(text: string): string {
  const line = text.replace(/\s+/g, " ");
  return line.length > EXCERPT ? `${line.slice(0, EXCERPT)}…` : line;
}
