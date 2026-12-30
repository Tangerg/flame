import type { ReactNode } from "react";
import { AsyncContent, SkeletonList, type NoticeAction } from "@flame/ui";
import { failureText } from "./errorText";
import type { Translate } from "./translate";

/** What a live read says for itself: that it is coming, why it failed, and that an earlier answer stands. */
export function SnapshotStatus({
  snapshot: { value, error, loading, reload },
  failed,
  status,
  finalFocus,
  explain = failureText,
  t,
  placeholder = <SkeletonList label={t("common.loading")} />,
}: {
  snapshot: {
    value?: unknown;
    error?: unknown;
    loading: boolean;
    reload(): void;
  };
  /** The heading while there is no answer at all. */
  failed?: string;
  status?: "warning" | "danger";
  placeholder?: ReactNode;
  finalFocus?: NoticeAction["finalFocus"];
  /** Says why in the words of a provider whose refusals are known. */
  explain?(error: unknown, t: Translate): string;
  t: Translate;
}) {
  return (
    <AsyncContent
      value={value}
      loading={loading ? placeholder : null}
      failure={
        error === undefined
          ? undefined
          : {
              status,
              title: failed,
              staleTitle: t("common.outOfDate"),
              message: explain(error, t),
              retry: {
                label: t("common.retry"),
                finalFocus,
                onClick: reload,
                isPending: loading,
              },
            }
      }
    />
  );
}
