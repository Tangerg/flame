import { Notice, SkeletonList } from "@flame/ui";
import { failureText } from "./errorText";
import type { Translate } from "./translate";

/** What a live read says for itself: that it is coming, why it failed, and that an earlier answer stands. */
export function SnapshotStatus({
  snapshot: { value, error, loading, reload },
  failed,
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
        onClick: reload,
        isPending: loading,
      }}
    >
      {failureText(error, t)}
    </Notice>
  );
}
