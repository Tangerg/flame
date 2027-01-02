import { createContext, type ReactNode, use } from "react";
import { AsyncContent, SkeletonList, type NoticeAction } from "@flame/ui";
import type { Remedy } from "./commandStatus";
import { failureText } from "./errorText";
import type { Translate } from "./translate";

/** The host's way to its page where a failure of the Runtime is put right. */
export const HostRemedy = createContext<Remedy>(() => undefined);

/** What a live read says for itself: that it is coming, why it failed, and that an earlier answer stands. */
export function SnapshotStatus({
  snapshot: { value, error, loading, reload },
  failed,
  status,
  finalFocus,
  explain = failureText,
  remedy,
  t,
  placeholder,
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
  /** What holds the place of the first answer. `null` leaves it empty. */
  placeholder?: ReactNode;
  finalFocus?: NoticeAction["finalFocus"];
  /** Says why in the words of a provider whose refusals are known. */
  explain?(error: unknown, t: Translate): string;
  /** It stands in for the retry. */
  remedy?: Remedy;
  t: Translate;
}) {
  const hostRemedy = use(HostRemedy);
  const waiting =
    placeholder === undefined ? (
      <SkeletonList label={t("common.loading")} />
    ) : (
      placeholder
    );
  return (
    <AsyncContent
      value={value}
      loading={loading && waiting}
      failure={
        error === undefined
          ? undefined
          : {
              status,
              title: failed,
              staleTitle: t("common.outOfDate"),
              message: explain(error, t),
              retry: remedy?.(error) ??
                hostRemedy(error) ?? {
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
