import { tupleKey } from "@/lib/tupleKey";
import * as stylex from "@stylexjs/stylex";
import { useT } from "@/lib/i18n/index";
import { useCodeActionLabels } from "@/ui/index";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
import {
  CodeBlock,
  Disclosure,
  Facts,
  RecordBody,
  RecordGroup,
  RecordSummary,
  vocab,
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
  const codeLabels = useCodeActionLabels();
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
          <Disclosure
            key={tupleKey(effect.processId, effect.effectId)}
            variant="row"
            title={
              <RecordSummary title={t("agent.unresolved.operation", { index: index + 1 })} />
            }
          >
            <Facts
              values={[
                [t("agent.unresolved.processId"), effect.processId],
                [t("agent.unresolved.effectId"), effect.effectId],
                [t("agent.unresolved.cause"), t(`agent.unresolved.causes.${effect.cause}`)],
                [t("agent.unresolved.reason"), effect.reason],
              ]}
            />
            {effect.detail && <RecordBody>{effect.detail}</RecordBody>}
            {effect.output && (
              <>
                <p {...stylex.props(styles.explanation, vocab.muted, typeStep.uiSm)}>
                  {t("agent.unresolved.output")}
                </p>
                <CodeBlock label={t("agent.unresolved.output")} labels={codeLabels}>
                  {effect.output}
                </CodeBlock>
              </>
            )}
          </Disclosure>
        ))}
      </RecordGroup>
    </div>
  );
}
