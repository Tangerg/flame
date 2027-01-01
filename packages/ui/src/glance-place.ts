import { createContext, use, type RefObject } from "react";

export interface GlancePlace {
  opener: RefObject<HTMLElement | null>;
  leave(): void;
}

/** The glance that this shows in, if it shows in one. */
export const GlanceContext = createContext<GlancePlace | null>(null);

/** Whether this shows among the rows of a glance, where one row says it all. */
export function useInGlance(): boolean {
  return use(GlanceContext) !== null;
}
