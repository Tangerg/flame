import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { Button } from "../basic/button";
import { Checkbox } from "../basic/checkbox";
import { bequeathFocus } from "../basic/record-focus";
import { pageRanges } from "./page-links";
import { PageOverview } from "./page-overview";
import { PageStepper } from "./page-stepper";
import { Toolbar } from "../basic/toolbar";
import { RecordBody } from "../basic/records";
import { space } from "../tokens.stylex";

const styles = stylex.create({
  include: { marginInlineStart: { default: space.s3, ":first-child": 0 } },
});

export interface PageChecklistOptions {
  page: number;
  pages: number;
  reviewed: ReadonlySet<number>;
  selected: readonly number[];
  onPageChange(page: number): void;
  onSelectionChange(pages: number[], checked: boolean): void;
}

export function usePageChecklist({
  page,
  pages,
  reviewed,
  selected,
  onPageChange,
  onSelectionChange,
}: PageChecklistOptions) {
  const controls = useRef<HTMLDivElement>(null);
  const included: ReadonlySet<number> = new Set(selected);
  let next: number | undefined;
  for (let offset = 1; offset < pages; offset++) {
    const candidate = ((page - 1 + offset) % pages) + 1;
    if (!included.has(candidate) && !reviewed.has(candidate)) {
      next = candidate;
      break;
    }
  }
  function reveal(number: number) {
    onPageChange(number);
    controls.current?.focus({ preventScroll: true });
    controls.current?.scrollIntoView({ block: "start" });
  }
  function setChecked(checked: boolean) {
    const changed = new Set(included);
    if (checked) {
      changed.add(page);
    } else {
      changed.delete(page);
    }
    onSelectionChange(
      [...changed].sort((a, b) => a - b),
      checked,
    );
  }
  return {
    controls,
    page,
    pages,
    reviewed,
    included,
    next,
    onPageChange,
    reveal,
    setChecked,
  };
}

export type PageChecklistState = ReturnType<typeof usePageChecklist>;

export function PageChecklist({
  checklist,
  labels,
  canAdd = true,
}: {
  checklist: PageChecklistState;
  labels: {
    page: string;
    previous: string;
    next: string;
    overview: string;
    pageLabel(page: number): string;
    reviewed: string;
    selected: string;
    include(page: number, reviewed: boolean): string;
  };
  canAdd?: boolean;
}) {
  const {
    controls,
    page,
    pages,
    included,
    reviewed,
    onPageChange,
    setChecked,
  } = checklist;
  if (pages < 1) return null;
  const checked = included.has(page);
  return (
    <Toolbar ref={controls} label={labels.page} tabIndex={-1}>
      <PageStepper
        page={page}
        pages={pages}
        onPageChange={onPageChange}
        labels={labels}
      />
      <PageOverview
        page={page}
        pages={pages}
        reviewed={reviewed}
        selected={included}
        onPageChange={onPageChange}
        labels={{
          open: labels.overview,
          page: labels.pageLabel,
          reviewed: labels.reviewed,
          selected: labels.selected,
        }}
      />
      <Checkbox
        checked={checked}
        disabled={!checked && !canAdd}
        onCheckedChange={setChecked}
        {...stylex.props(styles.include)}
      >
        {labels.include(page, reviewed.has(page))}
      </Checkbox>
    </Toolbar>
  );
}

function Summary({
  checklist,
  locale,
  labels,
}: {
  checklist: PageChecklistState;
  locale: string;
  labels: {
    pages: string;
    empty: string;
    selected(ranges: string): string;
    next(page: number): string;
  };
}) {
  const { included, next, reveal } = checklist;
  return (
    <Toolbar
      label={labels.pages}
      actions={
        next !== undefined && (
          <Button
            type="button"
            ref={bequeathFocus}
            variant="ghost"
            size="sm"
            onClick={() => reveal(next)}
          >
            {labels.next(next)}
          </Button>
        )
      }
    >
      <RecordBody>
        {included.size
          ? labels.selected(pageRanges([...included], locale))
          : labels.empty}
      </RecordBody>
    </Toolbar>
  );
}

PageChecklist.Summary = Summary;
