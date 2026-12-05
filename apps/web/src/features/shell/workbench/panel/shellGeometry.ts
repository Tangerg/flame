const DOCK_CONTENT_MIN_PX = 320;
export const CONVERSATION_READING_MIN_PX = 440;

export function fitDockAllocation(rowWidth: number, gap: number): number | null {
  const minimum = DOCK_CONTENT_MIN_PX + gap;
  return rowWidth >= CONVERSATION_READING_MIN_PX + minimum ? minimum : null;
}
