import { RecordTime } from "../basic/record-time";
import { RecordExcerpt, RecordSummary } from "../basic/records";
import type { TextSpan } from "../basic/text-match";

/** A message found by its words. `found` marks them in the excerpt. */
export function MessageResult({
  session,
  time,
  locale,
  excerpt,
  found,
}: {
  session: string;
  time: string;
  locale: string;
  excerpt: string;
  found: readonly TextSpan[];
}) {
  return (
    <RecordSummary
      title={session}
      time={<RecordTime at={time} locale={locale} variant="relative" />}
      description={<RecordExcerpt found={found}>{excerpt}</RecordExcerpt>}
    />
  );
}
