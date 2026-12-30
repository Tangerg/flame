import { SkeletonList } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";

/** Stands in for a section's rows. An opening window waits for the rows instead. */
export function CollectionLoading({
  count,
  variant,
}: {
  count?: number;
  variant: "compact" | "label";
}) {
  useStartupHold(true);
  return <SkeletonList count={count} variant={variant} label={useT()("common.loading")} />;
}
