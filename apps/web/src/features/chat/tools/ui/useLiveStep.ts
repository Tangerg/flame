import type { Request } from "@flame/runtime-client/wire";
import { useLayoutEffect, useRef, useState } from "react";
import { useUnanswered } from "@/features/agent/public/hitl";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { useHeld } from "@/lib/useHeld";

// Many steps are over before anyone could read them.
const READABLE_MS = 800;
// The next step is usually there before this.
const PAUSE_MS = 3000;

/** What a line tells while the Run is at work on it. */
export type LiveStep =
  | { kind: "waiting"; tool: ToolCall; request: Request }
  | { kind: "running"; tool: ToolCall }
  | { kind: "thinking"; since: number };

/** The newest value, once the one before has been there long enough to be read, or at once. */
function useReadable(newest: string | undefined, atOnce: boolean): string | undefined {
  const [shown, setShown] = useState(newest);
  const since = useRef(0);
  useLayoutEffect(() => {
    since.current = performance.now();
  }, [shown]);
  useLayoutEffect(() => {
    if (newest === shown) return;
    const rest =
      atOnce || shown === undefined ? 0 : since.current + READABLE_MS - performance.now();
    if (rest <= 0) {
      setShown(newest);
      return;
    }
    const timer = setTimeout(() => setShown(newest), rest);
    return () => clearTimeout(timer);
  }, [newest, shown, atOnce]);
  return shown;
}

/**
 * The step that some calls in a row are at. It stays while the model works out the next one,
 * and gives way to that. Nothing once the Run has gone on from here.
 */
export function useLiveStep(
  tools: readonly ToolCall[],
  awaiting: ReadonlyMap<string, Request>,
  restingSince: number | undefined,
): LiveStep | undefined {
  const request = useUnanswered(tools.flatMap(({ id }) => awaiting.get(id) ?? []));
  const waiting = request && tools.find(({ id }) => awaiting.get(id) === request);
  const running = waiting ?? tools.findLast(({ status }) => status === "running");
  const newest = running ?? (restingSince === undefined ? undefined : tools.at(-1));
  const shownId = useReadable(newest?.id, waiting !== undefined);
  const thinking = useHeld(restingSince !== undefined && !running, PAUSE_MS);
  if (waiting) return { kind: "waiting", tool: waiting, request };
  if (thinking && restingSince !== undefined) return { kind: "thinking", since: restingSince };
  const shown = newest && (tools.find(({ id }) => id === shownId) ?? newest);
  return shown && { kind: "running", tool: shown };
}
