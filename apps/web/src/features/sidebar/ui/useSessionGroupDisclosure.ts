import { useState } from "react";
import type { WorkSession } from "@/features/navigation/public/workIndex";

export function useSessionGroupDisclosure(
  sessions: readonly WorkSession[],
  activeSessionId: string,
  initiallyOpen = false,
) {
  const containsActive = sessions.some((session) => session.id === activeSessionId);
  const [open, setOpen] = useState(initiallyOpen || containsActive);
  const [selection, setSelection] = useState({ id: activeSessionId, revealed: containsActive });

  // Selection can arrive before the session catalog lists the newly created session.
  if (selection.id !== activeSessionId || (!selection.revealed && containsActive)) {
    setSelection({ id: activeSessionId, revealed: containsActive });
    if (containsActive && !open) setOpen(true);
  }

  return [open, setOpen] as const;
}
