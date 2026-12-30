import * as stylex from "@stylexjs/stylex";
import { NavRow, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";
import { useRuntimePresence } from "@/features/connection/public/serviceStatus";
import { useWorkAttention } from "@/features/navigation/public/workIndex";
import { useSidebar } from "./SidebarProvider";
import { CollectionSection } from "./CollectionSection";
import { FailureRow } from "./FailureRow";

const styles = stylex.create({
  list: { listStyle: "none", margin: 0, padding: 0 },
});

export function AttentionSection() {
  const t = useT();
  const { recents, hidden } = useSidebar().index;
  const { pending, isPending, inputFailure, retry } = useWorkAttention([...recents, ...hidden]);
  const runtime = useRuntimePresence();
  useStartupHold(runtime !== "missing" && isPending);

  if (pending.length === 0 && !inputFailure) return null;

  return (
    <CollectionSection section="pending" collapsedCount={pending.length}>
      {pending.length > 0 && (
        <ul role="list" {...stylex.props(styles.list, vocab.column)}>
          {pending.map(({ id, title, detail, open }) => (
            <li key={id}>
              <NavRow
                detail={<bdi>{detail}</bdi>}
                onClick={({ currentTarget }) => open(currentTarget)}
              >
                {title}
              </NavRow>
            </li>
          ))}
        </ul>
      )}
      {inputFailure && (
        <FailureRow
          failure={inputFailure}
          title={t("workIndex.pending.loadFailed")}
          onRetry={() => void retry()}
        />
      )}
    </CollectionSection>
  );
}
