import { createContext } from "react";
import type { StreamPacer } from "@/ui/atoms/stream-reveal";

// A row can leave the render window or move when a run completes.
export const TranscriptReaders = createContext<{
  streams: Map<string, StreamPacer>;
  fences: Map<string, object>;
  expandedPrompts: Set<string>;
} | null>(null);

/** Whether a search goes through the whole transcript, folded steps too. */
export const SearchableSteps = createContext(false);
