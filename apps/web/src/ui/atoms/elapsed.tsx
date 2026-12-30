import { durationText } from "@/lib/format";
import { useT } from "@/lib/i18n/index";
import { useElapsedMillis } from "@/lib/useElapsedMillis";

// Before this, nobody wonders whether something hangs.
const SHOWN_FROM_MS = 3000;

/** How long something has been going on, or went on until it was over. */
export function Elapsed({ since, until }: { since: number; until?: number }) {
  const t = useT();
  const passed = useElapsedMillis(until === undefined ? since : null);
  const end = until ?? since + passed;
  if (end - since < SHOWN_FROM_MS) return null;
  return <span aria-hidden="true">{durationText(t, since, end)}</span>;
}
