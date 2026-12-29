import { createContext, use } from "react";

/**
 * HeroUI's lifted surfaces (Card, Surface, Modal, Popover) publish this context, and its docs ask
 * fields on them for the secondary fill: the primary fill is the surface color itself in dark themes.
 */
export const SurfaceContext = createContext(false);

export function useFieldVariant<Variant extends string>(
  variant: Variant | undefined,
): Variant | "secondary" | undefined {
  const onSurface = use(SurfaceContext);
  return variant ?? (onSurface ? "secondary" : undefined);
}
