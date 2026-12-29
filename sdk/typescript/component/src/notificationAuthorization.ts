/**
 * The Web Notifications permission states, plus `unsupported` for a host that
 * cannot deliver system notifications. Hosts report one of these values.
 */
export const NotificationAuthorizationValues = [
  "unsupported",
  "default",
  "granted",
  "denied",
] as const;

export type NotificationAuthorization =
  (typeof NotificationAuthorizationValues)[number];
