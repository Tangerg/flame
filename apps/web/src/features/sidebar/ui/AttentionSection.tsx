import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { AgentRow } from "@/ui/agent/index";
import { DataError } from "@/ui/atoms/data-error";
import { useT } from "@/lib/i18n/index";
import { useWorkAttention, useWorkIndex } from "@/features/navigation/public/workIndex";
import { space } from "@flame/ui/tokens.stylex";
import { CollectionSection } from "./CollectionSection";

const styles = stylex.create({
  list: { listStyle: "none", margin: 0, padding: 0 },
});

export function AttentionSection() {
  const t = useT();
  const { recents, hidden } = useWorkIndex();
  const { pending, inputFailure, retry } = useWorkAttention([...recents, ...hidden]);

  if (pending.length === 0 && !inputFailure) return null;

  return (
    <CollectionSection
      title={t("workIndex.section.pending")}
      icon="bell"
      collapsible
      defaultOpen
      collapsedCount={pending.length}
    >
      {pending.length > 0 && (
        <ul role="list" {...stylex.props(styles.list, vocab.column)}>
          {pending.map(({ id, title, detail, open }) => (
            <li key={id}>
              <AgentRow
                look="quiet"
                revealOverflow
                detail={<bdi>{detail}</bdi>}
                onClick={({ currentTarget }) => open(currentTarget)}
              >
                {title}
              </AgentRow>
            </li>
          ))}
        </ul>
      )}
      {inputFailure && (
        <DataError
          failure={inputFailure}
          title={t("workIndex.pending.loadFailed")}
          sub=""
          size="compact"
          align="start"
          style={{ paddingInline: space.s2 }}
          onRetry={() => void retry()}
        />
      )}
    </CollectionSection>
  );
}
