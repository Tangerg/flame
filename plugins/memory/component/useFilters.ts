import { useRef, useState } from "react";
import type { MemoryItem } from "./useMemory";

// "all" lifts the filter; the others keep memories of that origin.
const UNFILTERED = "all";
export const ORIGINS = [UNFILTERED, "auto", "user"] as const;
export type Origin = (typeof ORIGINS)[number];

export function useFilters() {
  const [search, setSearch] = useState("");
  const [origin, setOrigin] = useState<Origin>(UNFILTERED);
  const [pinned, setPinned] = useState(false);
  const field = useRef<HTMLInputElement>(null);
  const query = search.trim().toLocaleLowerCase();
  return {
    search,
    setSearch,
    origin,
    setOrigin,
    pinned,
    setPinned,
    field,
    /** Names what they keep. */
    view: `${origin} ${pinned} ${query}`,
    active: Number(origin !== UNFILTERED) + Number(pinned),
    keeps: (item: MemoryItem) =>
      (origin === UNFILTERED || item.origin === origin) &&
      (!pinned || item.pinned) &&
      `${item.id} ${item.content}`.toLocaleLowerCase().includes(query),
    clear() {
      setSearch("");
      setOrigin(UNFILTERED);
      setPinned(false);
      field.current?.focus();
    },
  };
}

export type Filters = ReturnType<typeof useFilters>;
