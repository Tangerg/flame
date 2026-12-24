const DOCK_READING_MIN_PX = 320;
export const DOCK_DEFAULT_PX = 640;
export const CONVERSATION_READING_MIN_PX = 440;

/** The least width the Dock takes beside the conversation, or null where both cannot be read. */
export function fitDockAllocation(rowWidth: number, gap: number): number | null {
  const minimum = DOCK_READING_MIN_PX + gap;
  return rowWidth >= CONVERSATION_READING_MIN_PX + minimum ? minimum : null;
}
