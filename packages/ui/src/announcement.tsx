import type { ReactNode } from "react";

/**
 * Reads out an outcome the view already shows. Keep it mounted and change its
 * words: a live region that arrives together with them may stay silent.
 */
export function Announcement({ children }: { children: ReactNode }) {
  return (
    <span role="status" className="sr-only">
      {children}
    </span>
  );
}
