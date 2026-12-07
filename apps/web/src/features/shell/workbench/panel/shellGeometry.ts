const DOCK_CONTENT_MIN_PX = 320;
export const CONVERSATION_READING_MIN_PX = 440;

export function fitDockAllocation(
  rowWidth: number,
  gap: number,
  contentMinimum = DOCK_CONTENT_MIN_PX,
): number | null {
  const minimum = Math.max(DOCK_CONTENT_MIN_PX, contentMinimum) + gap;
  return rowWidth >= CONVERSATION_READING_MIN_PX + minimum ? minimum : null;
}
