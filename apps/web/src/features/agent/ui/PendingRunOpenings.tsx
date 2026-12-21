import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { prettyJSON } from "@frame/sdk/json";
import * as stylex from "@stylexjs/stylex";
import { Button, Disclosure } from "@flame/ui";
import { color, face, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";

import { useActiveSessionId } from "@/features/agent/application/session/activeSession";
import { type AgentOpeningCommand } from "@/features/agent/application/runtimeGateway";
const styles = stylex.create({
  card: {
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.s2,
    padding: space.s3,
    color: color.foreground,
  },
  title: { fontWeight: weight.semibold },
  detail: { width: "100%", maxHeight: "40vh", overflow: "auto" },
  content: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

export function PendingRunOpenings() {
  const agentAccess = useAgentDependencies();

  const t = useT();
  const sessionId = useActiveSessionId();
  const commands = agentAccess.view.useOpeningCommands();
  return commands.map((command) => (
    <section
      key={command.idempotencyKey}
      {...stylex.props(styles.card, typeStep.uiMd)}
      aria-label={t(command.operation === "start" ? "agent.opening.start" : "agent.opening.resume")}
    >
      <div {...stylex.props(styles.title)}>
        {t(command.operation === "start" ? "agent.opening.start" : "agent.opening.resume")}
      </div>
      <div role="status">
        {t(command.receipt === "unknown" ? "agent.command.unknown" : "agent.opening.notRecorded")}
      </div>
      <div {...stylex.props(styles.detail)}>
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("agent.opening.review")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              {command.input?.map((block, index) => (
                <p key={index} {...stylex.props(styles.content)}>
                  {block.kind === "text" ? block.text : `${block.kind} · ${block.sha256}`}
                </p>
              ))}
              <pre {...stylex.props(styles.content, face.mono, typeStep.uiSm)}>
                {prettyJSON(reviewedOptions(command))}
              </pre>
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      </div>
      <Button
        onClick={() => agentAccess.view.getSession(sessionId)?.actions?.retryOpening(command)}
        variant="ghost"
        size="sm"
      >
        {t("agent.command.retry")}
      </Button>
    </section>
  ));
}

function reviewedOptions(command: AgentOpeningCommand) {
  return command.operation === "start" ? (command.options ?? {}) : { answers: command.answers };
}
