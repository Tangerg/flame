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
import { type AgentRunOutcome, type Message } from "@/features/agent/public/sessionView";
import { useActiveSession, useCreateSession } from "@/features/agent/public/session";
import { newSessionForMessage } from "@/features/chat/message-actions/public/messageActions";
import { useCommandAction } from "@/features/command/public/commandAction";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { color, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import {
  EffectDetails,
  UnresolvedRunEffects,
} from "@/features/chat/message/ui/UnresolvedRunEffects";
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
    backgroundColor: surface.surfaceSecondary,
    boxShadow: "none",
    outline: { "@media (forced-colors: active)": "1px solid CanvasText" },
  },
  summary: {
    display: "flex",
    alignItems: "flex-start",
    flex: "1 1 18rem",
    minWidth: 0,
    gap: space.s2,
  },
  details: { width: "100%", minWidth: 0, color: color.muted, paddingInlineStart: space.s8 },
  heading: { width: "fit-content", maxWidth: "100%" },
  detailBody: { paddingBlock: space.s1 },
});

function EditInNewSession({ message, reasonId }: { message: Message; reasonId: string }) {
  const t = useT();
  const composer = useComposer();
  const session = useActiveSession();
  const createSession = useCreateSession();
  const available = useRuntimeCommandsAvailable();
  const action = useCommandAction({ fallback: t("session.error.create"), source: "session" });
  const destination = newSessionForMessage(composer, message, session);

  return (
    <Button
      variant="outline"
      size="sm"
      aria-describedby={reasonId}
      disabled={!available || !destination}
      isPending={action.busy}
      onClick={() => destination && action.run(() => createSession(destination))}
    >
      {t("agent.runOutcome.editInNewSession")}
    </Button>
  );
}

export function RootRunOutcome({
  runId,
  outcome,
  recovery,
  ref,
}: {
  runId: string;
  outcome: AgentRunOutcome;
  recovery?: { message: Message; restore(origin: HTMLElement): void };
  ref?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const reasonId = useId();
  const unconfirmed = outcome.type === "lost";
  const status = unconfirmed ? "warning" : "danger";
  const canceled = outcome.type === "canceled";
  const unresolved = outcome.unresolvedEffects?.length ? outcome.unresolvedEffects : undefined;
  const failure = isAgentRunFailure(outcome)
    ? describeSessionProblem(t, runFailureProblem(outcome))
    : null;
  const description = [
    failure?.headline !== t("runError.unknown") && failure?.headline,
    unresolved?.some((effect) => effect.subject?.type !== "Invocation") &&
      t("agent.runOutcome.checkBeforeRetry"),
  ]
    .filter(Boolean)
    .join(" ");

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
        <Alert status={status} role="presentation" {...stylex.props(ro.failure)}>
          <div {...stylex.props(ro.summary)}>
            <Alert.Indicator />
            <Alert.Content id={reasonId} {...stylex.props(vocab.min)}>
              <Alert.Title>
                {t(unconfirmed ? "agent.runOutcome.ended" : "agent.runOutcome.failed")}
              </Alert.Title>
              {description && <Alert.Description>{description}</Alert.Description>}
            </Alert.Content>
          </div>
          {recovery &&
            (unresolved ? (
              <EditInNewSession message={recovery.message} reasonId={reasonId} />
            ) : (
              <Button
                variant="outline"
                size="sm"
                aria-describedby={reasonId}
                onClick={(event) => recovery.restore(event.currentTarget)}
              >
                <Icon glyph={Undo} size="sm" />
                {t("agent.runOutcome.restoreMessage")}
              </Button>
            ))}
          {(failure.detail || unresolved) && (
            <Disclosure {...stylex.props(ro.details, typeStep.uiSm)}>
              <Disclosure.Heading {...stylex.props(ro.heading)}>
                <Disclosure.Trigger>
                  {t("agent.runOutcome.details")}
                  <Disclosure.Indicator />
                </Disclosure.Trigger>
              </Disclosure.Heading>
              <Disclosure.Content>
                <div {...stylex.props(ro.detailBody)}>
                  {failure.detail &&
                    !unresolved?.some((effect) => effect.problem?.message === failure.detail) && (
                      <RecordBody>{failure.detail}</RecordBody>
                    )}
                  {unresolved?.map((effect, index) => (
                    <EffectDetails
                      key={effect.id}
                      effect={effect}
                      index={unresolved.length > 1 ? index : undefined}
                    />
                  ))}
                </div>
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
      {!failure && <UnresolvedRunEffects outcome={outcome} />}
    </div>
  );
}
