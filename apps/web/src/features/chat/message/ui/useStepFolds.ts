import { type ReadingListHandle, readingViewport } from "@flame/ui";
import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { messageRowKey } from "@/features/agent/public/sessionView";
import { useAppearance } from "@/features/theme/public/appearance";
import type { BlockCtx } from "./blockContext";
import { transcriptSourceRowKey } from "./revealTranscriptTarget";

/** On the steps of a Run, wherever its transcript shows them. */
export const STEPS_OF = "data-steps-of";

const NO_RUNS: ReadonlySet<string> = new Set();

function runsAtWork(rows: readonly TranscriptRow[]): ReadonlySet<string> {
  const runs = new Set<string>();
  for (const { runOwner } of rows) {
    if (runOwner.kind === "owned" && runOwner.status !== "finished") runs.add(runOwner.runId);
  }
  return runs;
}

// Steps that go away under the reader's eyes would take their place in the text with them.
function areBeingRead(runId: string, list: ReadingListHandle): boolean {
  const viewport = readingViewport(list);
  if (!viewport) return false;
  const { isAtEnd, isFollowingEnd } = list.getState();
  const { activeElement } = viewport.ownerDocument;
  const selection = viewport.ownerDocument.getSelection();
  const selected = selection && !selection.isCollapsed ? selection.getRangeAt(0) : undefined;
  const frame = viewport.getBoundingClientRect();
  const steps = viewport.querySelectorAll(`[${STEPS_OF}="${CSS.escape(runId)}"]`);
  return [...steps].some((part) => {
    if (part.contains(activeElement) || selected?.intersectsNode(part)) return true;
    if (part.querySelector('[data-slot="activity-trigger"][aria-expanded="true"]')) return true;
    if (isAtEnd || isFollowingEnd) return false;
    const { top, bottom } = part.getBoundingClientRect();
    return bottom > frame.top && top < frame.bottom;
  });
}

export interface StepFolds {
  /** Undefined until it is settled whether the steps go behind their line. */
  isOpen(runId: string): boolean | undefined;
  setOpen(runId: string, open: boolean): void;
  /** The Run with a step that is about to be shown, so it opens at once. */
  revealed: string | undefined;
}

/**
 * Whether the steps to an answer show. They do while the Run is at work, and go behind one
 * line when it has answered, unless the reader is among them or wants to see all steps.
 */
export function useStepFolds(
  rows: readonly TranscriptRow[],
  list: { readonly current: ReadingListHandle | null },
  { expandedIds, onExpandedChange, quoted }: BlockCtx,
): StepFolds {
  const showSteps = useAppearance((s) => s.showActivitySteps);
  const exception = showSteps ? "folded" : "open";
  const [atWork, setAtWork] = useState(NO_RUNS);

  const setOpen = useCallback(
    (runId: string, open: boolean) => onExpandedChange(`${runId}:${exception}`, open !== showSteps),
    [onExpandedChange, exception, showSteps],
  );

  const quotedKey = quoted && transcriptSourceRowKey(rows, quoted);
  const quotedStep = quotedKey
    ? rows.find(
        ({ message, answeredInMs }) =>
          answeredInMs !== undefined && messageRowKey(message) === quotedKey,
      )
    : undefined;
  const revealed = quotedStep?.message.runId ?? undefined;
  useLayoutEffect(() => {
    if (revealed) setOpen(revealed, true);
  }, [revealed, setOpen]);

  const settle = useRef(setOpen);
  settle.current = setOpen;
  useLayoutEffect(() => {
    const working = runsAtWork(rows);
    if (working.size === atWork.size && [...working].every((runId) => atWork.has(runId))) return;
    for (const runId of atWork) {
      if (!working.has(runId) && list.current && areBeingRead(runId, list.current)) {
        settle.current(runId, true);
      }
    }
    setAtWork(working);
  }, [rows, atWork, list]);

  return useMemo(
    () => ({
      isOpen: (runId) =>
        atWork.has(runId) ? undefined : expandedIds.has(`${runId}:${exception}`) !== showSteps,
      setOpen,
      revealed,
    }),
    [atWork, expandedIds, exception, showSteps, setOpen, revealed],
  );
}
