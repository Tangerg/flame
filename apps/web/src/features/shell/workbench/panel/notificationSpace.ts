import { clamp } from "@/lib/clamp";

const TOP = "--toast-top";
const BOTTOM = "--toast-bottom";

/** Shows notifications above the composer and below the top of its conversation. */
export function placeNotifications(
  layer: HTMLElement,
  conversationTop: number,
  composerTop: number,
  windowHeight: number,
): void {
  const top = clamp(conversationTop, 0, windowHeight);
  layer.style.setProperty(TOP, `${top}px`);
  layer.style.setProperty(BOTTOM, `${windowHeight - clamp(composerTop, top, windowHeight)}px`);
}

/** Gives the notifications the whole window again. */
export function releaseNotifications(layer: HTMLElement): void {
  layer.style.removeProperty(TOP);
  layer.style.removeProperty(BOTTOM);
}
