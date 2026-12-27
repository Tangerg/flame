import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { Button } from "./button";
import { Dropdown } from "./dropdown";
import { Icon } from "./font-scale";
import { space } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

function ordered(pages: readonly number[]) {
  return [...new Set(pages)].sort((a, b) => a - b);
}

function ranges(pages: readonly number[]) {
  const parts: string[] = [];
  for (let i = 0; i < pages.length; i++) {
    const first = pages[i]!;
    while (pages[i + 1] === pages[i]! + 1) i++;
    parts.push(first === pages[i] ? String(first) : first + "–" + pages[i]);
  }
  return parts;
}

function join(parts: string[], locale: string) {
  return new Intl.ListFormat(locale, { style: "narrow" }).format(parts);
}

export function pageRanges(pages: readonly number[], locale: string) {
  return join(ranges(ordered(pages)), locale);
}

const styles = stylex.create({
  links: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s0_5,
    verticalAlign: "middle",
    fontVariantNumeric: "tabular-nums",
  },
  page: {
    fontVariantNumeric: "tabular-nums",
    whiteSpace: "nowrap",
    paddingInline: space.s1_5,
    minWidth: "var(--control-height-sm)",
  },
});

export interface PageLinksProps {
  pages: readonly number[];
  locale: string;
  label: string;
  pageLabel(page: number): string;
  currentPage?: number;
  disabled?: boolean;
  onPageChange(page: number, opener: HTMLButtonElement): void;
}

export function PageLinks({
  pages,
  locale,
  label,
  pageLabel,
  currentPage,
  disabled,
  onPageChange,
}: PageLinksProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  const choices = ordered(pages);
  if (!choices.length) return null;
  if (choices.length <= 3)
    return (
      <span role="group" aria-label={label} {...stylex.props(styles.links)}>
        {choices.map((page) => (
          <Tooltip.Button
            key={page}
            size="sm"
            variant={page === currentPage ? "tertiary" : "ghost"}
            aria-label={pageLabel(page)}
            aria-current={page === currentPage ? "page" : undefined}
            disabled={disabled}
            onClick={(event) => {
              if (page !== currentPage) onPageChange(page, event.currentTarget);
            }}
            {...stylex.props(styles.page)}
          >
            {page}
          </Tooltip.Button>
        ))}
      </span>
    );
  const parts = ranges(choices);
  const summary = parts.length > 2 ? parts[0] + "…" : join(parts, locale);
  return (
    <Dropdown disabled={disabled}>
      <Button
        ref={trigger}
        variant="ghost"
        size="sm"
        aria-label={label}
        {...stylex.props(styles.page)}
      >
        {summary}
        <Icon glyph={ChevronDown} size="xs" />
      </Button>
      <Dropdown.Popover placement="bottom start">
        <Dropdown.Menu aria-label={label}>
          {choices.map((page) => (
            <Dropdown.Item
              key={page}
              textValue={String(page)}
              aria-current={page === currentPage ? "page" : undefined}
              onAfterClose={() => {
                const opener = trigger.current;
                if (!opener) return;
                opener.focus({ preventScroll: true });
                if (page !== currentPage) onPageChange(page, opener);
              }}
            >
              {pageLabel(page)}
            </Dropdown.Item>
          ))}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
