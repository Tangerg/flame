import * as stylex from "@stylexjs/stylex";
import type { Effect } from "@flame/runtime-client/wire";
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
  detail: { paddingBlock: space.s2 },
});

export function EffectDetails({ effect, index }: { effect: Effect; index?: number }) {
  const t = useT();
  const invocation = effect.subject?.type === "Invocation";
  return (
    <div {...stylex.props(styles.root, styles.detail)}>
      {index !== undefined && (
        <span {...stylex.props(vocab.strong)}>
          {t("agent.unresolved.operation", { index: index + 1 })}
        </span>
      )}
      <Facts
        layout="rows"
        values={[
          [
            t("agent.unresolved.cause"),
            effect.problem?.code === "runtimeFailure" || effect.problem?.code === "termination"
              ? t(`agent.unresolved.causes.${effect.problem.code}`)
              : effect.problem?.code,
          ],
          [
            t(invocation ? "agent.unresolved.invocationId" : "agent.unresolved.processId"),
            effect.subject?.id && <code {...stylex.props(vocab.mono)}>{effect.subject.id}</code>,
          ],
          [t("agent.unresolved.effectId"), <code {...stylex.props(vocab.mono)}>{effect.id}</code>],
        ]}
      />
      {invocation && <RecordBody>{t("agent.unresolved.modelCheck")}</RecordBody>}
      {effect.problem?.message && <RecordBody>{effect.problem.message}</RecordBody>}
    </div>
  );
}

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
                  <EffectDetails effect={effect} />
                </Disclosure.Body>
              </Disclosure.Content>
            </Disclosure>
          </ListRow>
        ))}
      </RecordGroup>
    </div>
  );
}
