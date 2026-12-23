import { useRef, useState } from "react";

// "all" lifts a filter; every other value keeps only matching items.
export const UNFILTERED = "all";
export const ORIGIN_FILTERS = [UNFILTERED, "auto", "user"] as const;
export type OriginFilter = (typeof ORIGIN_FILTERS)[number];

// Filters narrow the accepted page on the client; they never reach the backend.
export function useMemoryFilters() {
  const [search, setSearch] = useState("");
  const [origin, setOrigin] = useState<OriginFilter>(UNFILTERED);
  const [pinned, setPinned] = useState(false);
  const searchElement = useRef<HTMLInputElement>(null);
  return {
    search,
    setSearch,
    origin,
    setOrigin,
    pinned,
    setPinned,
    searchElement,
    active: Number(origin !== UNFILTERED) + Number(pinned),
    reset() {
      setSearch("");
      setOrigin(UNFILTERED);
      setPinned(false);
    },
  };
}

export type MemoryFilterState = ReturnType<typeof useMemoryFilters>;
