import { LocationLinks } from "./location-links";

function ordered(pages: readonly number[]) {
  return [...new Set(pages)].sort((a, b) => a - b);
}

function ranges(pages: readonly number[]) {
  const parts: string[] = [];
  for (let i = 0; i < pages.length; i++) {
    const first = pages[i]!;
    while (pages[i + 1] === pages[i]! + 1) {
      i++;
    }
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
  const choices = ordered(pages);
  const parts = ranges(choices);
  return (
    <LocationLinks
      label={label}
      summary={parts.length > 2 ? parts[0] + "…" : join(parts, locale)}
      items={choices.map((page) => ({
        id: page,
        label: pageLabel(page),
        shortLabel: String(page),
        current: page === currentPage ? "page" : undefined,
      }))}
      disabled={disabled}
      onOpen={onPageChange}
    />
  );
}
