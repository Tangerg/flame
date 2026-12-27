import { Notice, type NoticeAction, SkeletonList } from "@flame/ui";
import { failureText } from "./errorText";
import type { Translate } from "./translate";

/** What a live read says for itself: that it is coming, why it failed, and that an earlier answer stands. */
export function SnapshotStatus({
  snapshot: { value, error, loading, reload },
  failed,
  finalFocus,
  explain = failureText,
  t,
}: {
  snapshot: {
    value?: unknown;
    error?: unknown;
    loading: boolean;
    reload(): void;
  };
  /** The heading while there is no answer at all. */
  failed: string;
  finalFocus?: NoticeAction["finalFocus"];
  /** Says why in the words of a provider whose refusals are known. */
  explain?(error: unknown, t: Translate): string;
  t: Translate;
}) {
  if (error === undefined)
    return value === undefined && <SkeletonList label={t("common.loading")} />;
  return (
    <Notice
      status="danger"
      title={value === undefined ? failed : t("common.outOfDate")}
      action={{
        label: t("common.retry"),
        finalFocus,
        onClick: reload,
        isPending: loading,
      }}
    >
      {explain(error, t)}
    </Notice>
  );
}
