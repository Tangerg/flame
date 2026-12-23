import { clamp } from "@/lib/clamp";

export const NOTIFICATION_TOP_PROPERTY = "--notification-top";
export const NOTIFICATION_BOTTOM_PROPERTY = "--notification-bottom";

interface NotificationInsets {
  top: number;
  bottom: number;
}

/** Viewport insets of the conversation above the composer, clamped to the viewport. */
export function notificationInsets(
  conversationTop: number,
  composerTop: number,
  viewportHeight: number,
): NotificationInsets {
  const top = clamp(conversationTop, 0, viewportHeight);
  return { top, bottom: viewportHeight - clamp(composerTop, top, viewportHeight) };
}
