import { Button, Toolbar } from "@flame/ui";
import type { PageDirection } from "./cursorPager";
import type { Translate } from "./translate";

/** The way to the pages before and after the one shown. A single page has none. */
export function PageControls({
  label,
  previous,
  next,
  loading,
  onMove,
  t,
}: {
  label: string;
  /** Whether there is such a page. */
  previous: boolean;
  next: boolean;
  loading?: boolean;
  onMove(direction: PageDirection): void;
  t: Translate;
}) {
  if (!previous && !next) return null;
  const pages = [
    { to: "previous", exists: previous, name: t("common.previousPage") },
    { to: "next", exists: next, name: t("common.nextPage") },
  ] as const;
  return (
    <Toolbar label={label}>
      {pages.map(({ to, exists, name }) => (
        <Button
          key={to}
          variant="ghost"
          size="sm"
          disabled={loading || !exists}
          focusableWhenDisabled
          onClick={() => onMove(to)}
        >
          {name}
        </Button>
      ))}
    </Toolbar>
  );
}
