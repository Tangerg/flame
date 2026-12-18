import * as stylex from "@stylexjs/stylex";
import { useId, type Ref } from "react";
import { Stop, Undo } from "@flame/icons/react";
import { Alert, Button, Disclosure, Icon, RecordBody, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  describeSessionProblem,
  isAgentRunFailure,
  runFailureProblem,
} from "@/features/agent/public/run";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
import { color, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { UnresolvedRunEffects } from "@/features/chat/message/ui/UnresolvedRunEffects";
const ro = stylex.create({
  frame: { marginTop: space.s4, display: "flex", flexDirection: "column", gap: space.s3 },
  // The activity line's mark box and gap, so the outcome shares the text edge of the rows above it.
  line: {
    display: "flex",
    minWidth: 0,
    alignItems: "flex-start",
    gap: space.s2,
    color: color.foregroundFaint,
  },
  mark: { width: space.s4, justifyContent: "center" },
  text: {
    minWidth: 0,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  failure: {
    gap: space.s2,
    boxShadow: "none",
    outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
  },
  danger: { backgroundColor: surface.dangerSoft },
  warning: { backgroundColor: surface.warningSoft },
  summary: {
    display: "flex",
    alignItems: "flex-start",
    flex: "1 1 18rem",
    minWidth: 0,
    gap: space.s2,
  },
  details: { width: "100%", minWidth: 0, color: color.muted },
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
  const status = unconfirmed ? "warning" : "danger";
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
        // The transcript announces live changes. Loading history must stay silent.
        <Alert status={status} role="presentation" {...stylex.props(ro.failure, ro[status])}>
          <div {...stylex.props(ro.summary)}>
            <Alert.Indicator />
            <Alert.Content id={reasonId} {...stylex.props(vocab.min)}>
              <Alert.Title>
                {t(unconfirmed ? "agent.runOutcome.ended" : "agent.runOutcome.failed")}
              </Alert.Title>
              {failure.headline !== t("runError.unknown") && (
                <Alert.Description>{failure.headline}</Alert.Description>
              )}
            </Alert.Content>
          </div>
          {onRestore && (
            <Button
              variant="ghost"
              size="sm"
              aria-describedby={reasonId}
              onClick={(event) => onRestore(event.currentTarget)}
            >
              <Icon glyph={Undo} size="sm" />
              {t("agent.runOutcome.restoreMessage")}
            </Button>
          )}
          {failure.detail && (
            <Disclosure {...stylex.props(ro.details, typeStep.uiSm)}>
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
        </Alert>
      )}
      {canceled && (
        <div {...stylex.props(ro.line, typeStep.uiMd)}>
          <span {...stylex.props(vocab.hold, vocab.firstLine, ro.mark)}>
            <Icon glyph={Stop} size="md" />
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
