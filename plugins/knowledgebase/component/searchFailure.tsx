import type { Remedy, Translate } from "@flame/component-sdk";
import { Notice } from "@flame/ui";
import { refusalCode, refusalText } from "./refusals";
import type { Reindexing } from "./useReindex";

/** Why the contents were not searched, with the way to search them after all. */
export function SearchFailure({
  error,
  remedy,
  reindexing: { done, total, isHeld, start },
  onRetry,
  t,
}: {
  error: unknown;
  remedy: Remedy;
  reindexing: Reindexing;
  onRetry(): void;
  t: Translate;
}) {
  if (refusalCode(error) !== "embedding_space_changed") {
    return (
      <Notice
        status="danger"
        title={t("contents.failed")}
        action={remedy(error) ?? { label: t("common.retry"), onClick: onRetry }}
      >
        {refusalText(error, t)}
      </Notice>
    );
  }
  const isRunning = done !== undefined;
  return (
    <Notice
      status="warning"
      title={t("reindex.needed")}
      action={{
        label: t("reindex"),
        isPending: isRunning,
        disabled: isHeld && !isRunning,
        onClick: () => void start(onRetry),
      }}
    >
      {isRunning
        ? t("reindex.running", { done: done + 1, total })
        : t("reindex.why")}
    </Notice>
  );
}
