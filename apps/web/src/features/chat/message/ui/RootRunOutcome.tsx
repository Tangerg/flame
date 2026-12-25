import * as stylex from "@stylexjs/stylex";
import { useId, type ReactNode, type Ref } from "react";
import { Alert, CircleAlert, Stop } from "@flame/icons/react";
import { Disclosure, Icon, RecordBody, vocab } from "@flame/ui";
import { activityLine } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { describeRunFailure, isAgentRunFailure } from "@/features/agent/public/run";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
import {
  EffectDetails,
  unresolvedActions,
  UnresolvedRunEffects,
} from "@/features/chat/message/ui/UnresolvedRunEffects";

const ro = stylex.create({
  frame: { display: "flex", flexDirection: "column", gap: space.s1 },
  // The activity line's mark box and gap, so the outcome shares the text edge of the rows above it.
  line: { display: "flex", minWidth: 0, alignItems: "flex-start", gap: space.s2 },
  mark: { width: space.s4, justifyContent: "center" },
  body: {
    display: "flex",
    minWidth: 0,
    flexWrap: "wrap",
    alignItems: "flex-start",
    columnGap: space.s3,
    rowGap: space.s3,
  },
  text: { minWidth: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  // Level with the first line of the text, which keeps the height of an activity line.
  actions: {
    display: "flex",
    flexWrap: "wrap",
    gap: space.s2,
    marginBlock: "calc((1lh - var(--control-height-sm)) / 2)",
  },
  canceled: { color: color.foregroundFaint },
  details: { marginInlineStart: space.s6, color: color.muted },
  heading: { width: "fit-content", maxWidth: "100%" },
  detailBody: { paddingBlock: space.s1 },
});

/** How a Run ended other than well, said in one line, with what can be done about it. */
export function RootRunOutcome({
  runId,
  outcome,
  actions,
  ref,
}: {
  runId: string;
  outcome: AgentRunOutcome;
  actions?: ReactNode;
  ref?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const reasonId = useId();
  const canceled = outcome.type === "canceled";
  const failure = isAgentRunFailure(outcome) ? describeRunFailure(t, outcome) : null;
  const effects = unresolvedActions(outcome);
  const told = failure?.headline ?? (canceled ? t("agent.runOutcome.canceled") : undefined);
  if (!told && effects.length === 0) return null;
  const explained = outcome.type === "lost" && outcome.loss.reason === "unresolvedEffects";

  return (
    <div
      ref={ref}
      data-slot="run-outcome"
      data-run-id={runId}
      role="group"
      tabIndex={-1}
      aria-labelledby={told ? reasonId : undefined}
      aria-label={told ? undefined : t("agent.unresolved.summary")}
      {...stylex.props(ro.frame)}
    >
      {told && (
        <div
          {...stylex.props(
            ro.line,
            activityLine.row,
            activityLine.openingText,
            typeStep.uiMd,
            canceled && ro.canceled,
          )}
        >
          <span
            {...stylex.props(
              vocab.firstLine,
              ro.mark,
              failure && (outcome.type === "lost" ? vocab.warning : vocab.danger),
            )}
          >
            <Icon
              glyph={canceled ? Stop : outcome.type === "lost" ? Alert : CircleAlert}
              size="md"
            />
          </span>
          <div {...stylex.props(ro.body)}>
            <span id={reasonId} {...stylex.props(ro.text)}>
              {told}
              {canceled && outcome.detail && ` · ${outcome.detail}`}
              {failure &&
                effects.length > 0 &&
                !explained &&
                ` ${t("agent.runOutcome.checkBeforeRetry")}`}
            </span>
            {actions && <div {...stylex.props(ro.actions)}>{actions}</div>}
          </div>
        </div>
      )}
      {failure && (failure.detail || effects.length > 0) && (
        <Disclosure {...stylex.props(ro.details, typeStep.uiSm)}>
          <Disclosure.Heading {...stylex.props(ro.heading)}>
            <Disclosure.Trigger>
              {t("agent.runOutcome.details")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <div {...stylex.props(ro.detailBody)}>
              {failure.detail && <RecordBody>{failure.detail}</RecordBody>}
              {effects.map((effect, index) => (
                <EffectDetails
                  key={effect.id}
                  effect={effect}
                  index={effects.length > 1 ? index : undefined}
                />
              ))}
            </div>
          </Disclosure.Content>
        </Disclosure>
      )}
      {!failure && <UnresolvedRunEffects outcome={outcome} />}
    </div>
  );
}
