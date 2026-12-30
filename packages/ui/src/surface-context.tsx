import { createContext, type ReactNode } from "react";

/**
 * Whether what is drawn here stands on a card, a dialog or a popover. A field there takes a
 * quiet fill, because the fill it has on a page is the color of that surface, and a notice
 * has no plane of its own. The place under a row for its notice says so too: a plane would
 * part the two.
 */
export const SurfaceContext = createContext(false);

/** Whether what opens here tells more about a record, a request or another disclosure. */
export const DetailContext = createContext(false);

/** What a dialog, a popover or a drawer shows, wherever it was opened from. */
export function OverlayContent({ children }: { children: ReactNode }) {
  return (
    <SurfaceContext value>
      <DetailContext value={false}>{children}</DetailContext>
    </SurfaceContext>
  );
}
