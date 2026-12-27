import { Notice } from "@flame/ui";
import type { KeptStateIssue } from "./keptState";
import type { Translate } from "./translate";

export function KeptStateNotice({
  issues,
  title,
  t,
}: {
  issues: readonly (KeptStateIssue | undefined)[];
  title?: string;
  t: Translate;
}) {
  const failed = issues.filter((issue) => issue !== undefined);
  if (!failed.length) return null;
  const kinds = new Set(failed.map((issue) => issue.kind));
  if (kinds.size > 1) kinds.delete("read");
  return (
    <Notice
      status="warning"
      title={title}
      action={
        kinds.size === 1 && kinds.has("changed")
          ? undefined
          : {
              label: t("common.retry"),
              onClick: () => failed.forEach((issue) => issue.retry()),
            }
      }
    >
      {Array.from(kinds, (kind) => t(`common.kept.${kind}`)).join(" ")}
    </Notice>
  );
}
