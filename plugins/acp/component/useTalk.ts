import { projectNumber } from "@frame/sdk/json";
import {
  contributionTopic,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { METHODS } from "./methods";
import type { Event, Operations, Session, Tool } from "./operations";

export type ToolCall = Omit<Tool, "others"> & { others: number };

/** A message, a thought, a call or an interruption, in its place. */
export type Entry = Omit<Event, "place" | "tool"> & {
  place: number;
  tool?: ToolCall;
};

export type Talk = Omit<Session, "events"> & { entries: readonly Entry[] };

function entryOf({ place, tool, ...event }: Event): Entry {
  return {
    ...event,
    place: projectNumber(place),
    tool: tool && { ...tool, others: projectNumber(tool.others ?? 0) },
  };
}

const isUnchanged = (before: Entry, entry: Entry) =>
  before.kind === entry.kind &&
  before.text === entry.text &&
  before.truncated === entry.truncated &&
  JSON.stringify(before.tool) === JSON.stringify(entry.tool);

/** An entry that did not change stays the same object, so it is not drawn again. */
function talkOf({ events, ...session }: Session, previous?: Talk): Talk {
  const known = new Map(previous?.entries.map((entry) => [entry.place, entry]));
  return {
    ...session,
    entries: events.map((event) => {
      const entry = entryOf(event);
      const before = known.get(entry.place);
      return before && isUnchanged(before, entry) ? before : entry;
    }),
  };
}

/** What was said and done in the opened session, followed while it is shown. */
export function useTalk(
  context: WorkbenchContext,
  operations: Operations,
  id: string | undefined,
) {
  const reading = useRuntimeSnapshot<Talk | undefined>(
    context,
    id === undefined ? [] : [contributionTopic(context)],
    async (signal, previous) =>
      id === undefined
        ? undefined
        : talkOf(await operations.query(METHODS.get, { id }, signal), previous),
    id,
  );
  const { value } = reading;
  return { ...reading, value: value?.id === id ? value : undefined };
}

export type TalkReading = ReturnType<typeof useTalk>;
