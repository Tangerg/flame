import type { ReactNode, RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import { FilterBar, isImeKey, RecordMeta, SegmentedControl } from "@flame/ui";
import { PARTS, type Part } from "./address";
import type { Claim, ListedWork } from "./operations";

/** The parts of a project, how much in each needs another look, and the search in one. */
export function PartsBar({
  part,
  claims,
  works,
  onPart,
  field,
  typed,
  onTyped,
  onSearch,
  action,
  t,
}: {
  part: Part;
  claims: readonly Claim[];
  works: readonly ListedWork[];
  onPart(part: Part): void;
  field: RefObject<HTMLInputElement | null>;
  typed: string;
  onTyped(value: string): void;
  onSearch(): void;
  action: ReactNode;
  t: Translate;
}) {
  const attention = {
    materials: 0,
    claims: claims.filter(({ state }) => state !== "current").length,
    works: works.filter(({ changes }) => changes.length > 0).length,
  };
  return (
    <FilterBar
      label={t("title")}
      lists={
        <SegmentedControl
          aria-label={t("part.label")}
          value={part}
          onValueChange={onPart}
          options={PARTS.map((value) => {
            const label = t(`part.${value}`);
            const count = attention[value];
            return {
              value,
              label,
              "aria-label":
                count > 0
                  ? t("part.attention", { part: label, count })
                  : undefined,
              detail: count > 0 && (
                <RecordMeta tone="warning">{count}</RecordMeta>
              ),
            };
          })}
        />
      }
      search={{
        ref: field,
        label: t(`search.${part}`),
        clearLabel: t("common.clearSearch"),
        value: typed,
        onValueChange: onTyped,
        onKeyDown: (event) => {
          if (event.key === "Enter" && !isImeKey(event.nativeEvent)) onSearch();
        },
      }}
      actions={action}
    />
  );
}
