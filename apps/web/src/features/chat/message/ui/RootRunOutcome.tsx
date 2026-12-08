import * as stylex from "@stylexjs/stylex";
import { useId, type Ref } from "react";
import { Icon } from "@/ui/index";
import { Button, Disclosure, RecordBody, vocab, ButtonPrimitive, Link } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  describeSessionProblem,
  isAgentRunFailure,
  runFailureProblem,
} from "@/features/agent/public/run";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { UnresolvedRunEffects } from "@/features/chat/message/ui/UnresolvedRunEffects";
const ro = stylex.create({
  frame: { marginTop: space.s4 },
  line: {
    marginBlock: space.s2,
    display: "flex",
    minWidth: 0,
    alignItems: "flex-start",
    // TranscriptMark's gap, so stacked quiet lines share one text edge.
    gap: space.s1_5,
    color: color.foregroundFaint,
  },
  text: {
    minWidth: 0,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  failure: { color: color.muted },
  recovery: { display: "block", marginTop: space.s1 },
});

export function RootRunOutcome({
  runId,
  outcome,
  onRestore,
  ref,
}: {
  runId: string;
  outcome: AgentRunOutcome;
  onRestore?: (origin: HTMLElement) => void;
  ref?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const reasonId = useId();
  const unconfirmed = outcome.type === "lost";
  const canceled = outcome.type === "canceled";
  const failure = isAgentRunFailure(outcome)
    ? describeSessionProblem(t, runFailureProblem(outcome))
    : null;

  return (
    <div
      ref={ref}
      data-slot="run-outcome"
      data-run-id={runId}
      role="group"
      tabIndex={-1}
      aria-labelledby={failure || canceled ? reasonId : undefined}
      aria-label={failure || canceled ? undefined : t("agent.unresolved.summary")}
      {...stylex.props(ro.frame)}
    >
      {failure && (
        <div {...stylex.props(ro.line, ro.failure, typeStep.uiSm)}>
          <span
            {...stylex.props(
              vocab.hold,
              vocab.firstLine,
              unconfirmed ? vocab.warning : vocab.danger,
            )}
          >
            <Icon name="alert" size="xs" />
          </span>
          <div {...stylex.props(ro.text)}>
            <span id={reasonId}>
              <span {...stylex.props(vocab.strong)}>
                {t(unconfirmed ? "agent.runOutcome.ended" : "agent.runOutcome.failed")}
              </span>
              {failure.headline !== t("runError.unknown") && ` · ${failure.headline}`}
            </span>
            {onRestore && (
              <span {...stylex.props(ro.recovery)}>
                <Link
                  aria-describedby={reasonId}
                  onClick={(event) => onRestore(event.currentTarget)}
                  render={<ButtonPrimitive />}
                >
                  {t("agent.runOutcome.restoreMessage")}
                </Link>
              </span>
            )}
            {failure.detail && (
              <Disclosure>
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    {t("agent.runOutcome.details")}
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                </Disclosure.Heading>
                <Disclosure.Content>
                  <Disclosure.Body>
                    <RecordBody>{failure.detail}</RecordBody>
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
            )}
          </div>
        </div>
      )}
      {canceled && (
        <div {...stylex.props(ro.line, typeStep.uiSm)}>
          <span {...stylex.props(vocab.hold, vocab.firstLine)}>
            <Icon name="stop" size="xs" />
          </span>
          <span id={reasonId} {...stylex.props(ro.text)}>
            <span>{t("agent.runOutcome.canceled")}</span>
            {outcome.detail && <span>{` · ${outcome.detail}`}</span>}
          </span>
        </div>
      )}
      <UnresolvedRunEffects outcome={outcome} />
    </div>
  );
}
