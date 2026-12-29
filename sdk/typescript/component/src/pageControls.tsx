import { useLayoutEffect, useRef, type RefObject } from "react";
import { Button, Toolbar, handoffFocus } from "@flame/ui";
import type { PageDirection } from "./cursorPager";
import type { Translate } from "./translate";

/** The way to the pages before and after the one shown. A single page has none. */
export function PageControls({
  label,
  labels,
  previous,
  next,
  loading,
  start,
  onMove,
  t,
}: {
  label: string;
  labels?: Record<PageDirection, string>;
  /** Whether there is such a page. */
  previous: boolean;
  next: boolean;
  loading?: boolean | PageDirection;
  start?: { page: number; first: RefObject<HTMLElement | null> };
  onMove(direction: PageDirection): void;
  t: Translate;
}) {
  const controls = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const target = start?.first.current;
    if (controls.current && target && handoffFocus(controls.current, target)) {
      target.scrollIntoView({ block: "center" });
    }
  }, [start?.page, start?.first]);
  if (!previous && !next) return null;
  const pages = [
    {
      to: "previous",
      exists: previous,
      name: labels?.previous ?? t("common.previousPage"),
    },
    { to: "next", exists: next, name: labels?.next ?? t("common.nextPage") },
  ] as const;
  return (
    <Toolbar ref={controls} label={label}>
      {pages.map(({ to, exists, name }) => (
        <Button
          key={to}
          variant="ghost"
          size="sm"
          disabled={Boolean(loading) || !exists}
          isPending={loading === to}
          focusableWhenDisabled
          onClick={() => onMove(to)}
        >
          {name}
        </Button>
      ))}
    </Toolbar>
  );
}
