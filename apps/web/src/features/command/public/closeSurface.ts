const CLOSES = "data-workbench-close";

/** Marks what the command to close leaves while the focus is there. */
export function closeSurfaceMarker(closes: "conversation" | "view") {
  return { [CLOSES]: closes };
}

/** What the command to close would leave from an element. */
export function closestCloseSurface(element: Element) {
  const surface = element.closest<HTMLElement>(`[${CLOSES}]`);
  return surface && { surface, closes: surface.getAttribute(CLOSES) };
}
