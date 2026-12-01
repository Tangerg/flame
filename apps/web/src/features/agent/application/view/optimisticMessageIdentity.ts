export const OPTIMISTIC_USER_MESSAGE_PREFIX = "local-";

const OPTIMISTIC_STEER_MESSAGE_PREFIX = `${OPTIMISTIC_USER_MESSAGE_PREFIX}steer-`;

export function steerMessageId(idempotencyKey: string): string {
  return `${OPTIMISTIC_STEER_MESSAGE_PREFIX}${idempotencyKey}`;
}

// A retired steer stays visible beside its committed Item, never as it.
export function retiredSteerMessageId(userItemId: string): string {
  return `retired-steer:${userItemId}`;
}
