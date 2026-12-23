import * as stylex from "@stylexjs/stylex";
import { useT } from "@/lib/i18n/index";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
import {
  Disclosure,
  Facts,
  RecordBody,
  RecordGroup,
  RecordSummary,
  vocab,
  ListRow,
} from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  root: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    minWidth: 0,
    gap: space.s2,
  },
  explanation: { margin: 0 },
});

export function UnresolvedRunEffects({ outcome }: { outcome?: AgentRunOutcome | null }) {
  const t = useT();
  const effects = outcome?.unresolvedEffects;
  if (!effects?.length) return null;
  const loss = outcome?.type === "lost" ? outcome.loss.reason : null;
  const alreadyExplained = loss === "unresolvedEffects" || loss === "unresolvedModelCall";
  return (
    <div {...stylex.props(styles.root)}>
      {!alreadyExplained && (
        <p {...stylex.props(styles.explanation, vocab.muted, typeStep.uiSm)}>
          {t("agent.unresolved.summary")}
        </p>
      )}
      <RecordGroup variant="list">
        {effects.map((effect, index) => (
          <ListRow key={effect.id}>
            <Disclosure>
              <Disclosure.Heading>
                <Disclosure.Trigger>
                  <RecordSummary title={t("agent.unresolved.operation", { index: index + 1 })} />
                  <Disclosure.Indicator />
                </Disclosure.Trigger>
              </Disclosure.Heading>
              <Disclosure.Content>
                <Disclosure.Body>
                  <Facts
                    values={[
                      [
                        effect.subject?.type === "Invocation"
                          ? t("agent.unresolved.invocationId")
                          : t("agent.unresolved.processId"),
                        effect.subject?.id,
                      ],
                      [t("agent.unresolved.effectId"), effect.id],
                      [
                        t("agent.unresolved.cause"),
                        effect.problem?.code === "runtimeFailure" ||
                        effect.problem?.code === "termination"
                          ? t(`agent.unresolved.causes.${effect.problem.code}`)
                          : effect.problem?.code,
                      ],
                    ]}
                  />
                  {effect.subject?.type === "Invocation" && (
                    <RecordBody>{t("agent.unresolved.modelCheck")}</RecordBody>
                  )}
                  {effect.problem?.message && <RecordBody>{effect.problem.message}</RecordBody>}
                </Disclosure.Body>
              </Disclosure.Content>
            </Disclosure>
          </ListRow>
        ))}
      </RecordGroup>
    </div>
  );
}
