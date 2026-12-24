import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  type ReactNode,
  type Ref,
} from "react";
import { Bookmark } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  Metadata,
  PanelSection,
  RecordGroup,
  RecordMeta,
  handoffFocus,
} from "@flame/ui";
import { MemoryRow, type MemoryRowProps } from "./MemoryRow";
import { type MemoryPage } from "./types";
import { UNFILTERED, type MemoryFilterState } from "./useMemoryFilters";

// A page already lists pending items ahead of active ones, so these follow its order.
const GROUPS = [
  { status: "pending", title: "status.pending" },
  { status: "active", title: "catalog.title" },
] as const;

export function MemoryReport({
  page,
  pageNumber,
  summary,
  filters,
  feedback,
  locale,
  ...row
}: {
  page?: MemoryPage;
  pageNumber: number;
  summary: Ref<HTMLParagraphElement>;
  filters: MemoryFilterState;
  feedback: ReactNode;
  locale: string;
} & Omit<MemoryRowProps, "item" | "date">) {
  const { canRestoreFocus, t } = row;
  const { search, searchElement, origin, pinned } = filters;
  const retiredRow = useRef<HTMLElement>(null);
  const rowRef = useCallback((node: HTMLElement | null) => {
    if (!node) return;
    if (retiredRow.current === node) retiredRow.current = null;
    return () => {
      // At detachment the row can still tell whether it owns focus.
      if (node.contains(node.ownerDocument.activeElement))
        retiredRow.current = node;
    };
  }, []);
  useLayoutEffect(() => {
    const node = retiredRow.current;
    retiredRow.current = null;
    if (!node || node.isConnected || !canRestoreFocus()) return;
    const doc = node.ownerDocument;
    if (doc.activeElement === doc.body)
      handoffFocus(doc.body, searchElement.current);
  });
  const date = useMemo(
    () => new Intl.DateTimeFormat(locale, { dateStyle: "medium" }),
    [locale],
  );

  const rows = page?.rows ?? [];
  const query = search.toLocaleLowerCase();
  const matching = rows.filter(
    (item) =>
      (origin === UNFILTERED || item.origin === origin) &&
      (!pinned || item.pinned) &&
      `${item.id} ${item.content} ${item.sessionId}`
        .toLocaleLowerCase()
        .includes(query),
  );
  return (
    <>
      {feedback}
      {page && (pageNumber > 1 || page.nextCursor) && (
        <Metadata ref={summary} tabIndex={-1}>
          {t("common.page", { page: pageNumber })}
        </Metadata>
      )}
      {page && !matching.length && (
        <EmptyState
          icon={Bookmark}
          size="compact"
          title={t(
            rows.length
              ? "catalog.empty.filtered.title"
              : "catalog.empty.none.title",
          )}
          action={
            rows.length > 0 && (
              <Button
                onClick={() => {
                  filters.reset();
                  searchElement.current?.focus();
                }}
                variant="tertiary"
                size="sm"
              >
                {t("catalog.empty.filtered.action")}
              </Button>
            )
          }
        />
      )}
      {GROUPS.map(({ status, title }) => {
        const shown = matching.filter((item) => item.status === status);
        const total = rows.filter((item) => item.status === status).length;
        if (!shown.length) return null;
        return (
          <PanelSection
            key={status}
            title={
              <>
                {t(title)}
                {"\u2002"}
                <RecordMeta>
                  {shown.length < total
                    ? t("catalog.matching", { matching: shown.length, total })
                    : total}
                </RecordMeta>
              </>
            }
          >
            <RecordGroup variant="list">
              {shown.map((item) => (
                <MemoryRow
                  key={item.id}
                  {...row}
                  ref={rowRef}
                  item={item}
                  date={date}
                />
              ))}
            </RecordGroup>
          </PanelSection>
        );
      })}
    </>
  );
}
