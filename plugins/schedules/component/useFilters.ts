import { useRef, useState } from "react";
import type { Schedule } from "./useSchedules";

// "all" lifts the filter; the others keep schedules in that state.
const UNFILTERED = "all";
export const STATUSES = [UNFILTERED, "enabled", "disabled"] as const;
export type Status = (typeof STATUSES)[number];

export function useFilters(wordsOf: (item: Schedule) => string) {
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<Status>(UNFILTERED);
  const field = useRef<HTMLInputElement>(null);
  const query = search.trim().toLocaleLowerCase();
  return {
    search,
    setSearch,
    status,
    setStatus,
    field,
    /** Names what they keep. */
    view: `${status} ${query}`,
    isActive: status !== UNFILTERED,
    keeps: (item: Schedule) =>
      (status === UNFILTERED ||
        (item.nextRunAt !== undefined) === (status === "enabled")) &&
      wordsOf(item).toLocaleLowerCase().includes(query),
    clear() {
      setSearch("");
      setStatus(UNFILTERED);
      field.current?.focus();
    },
  };
}

export type Filters = ReturnType<typeof useFilters>;
