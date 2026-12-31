import { createContext } from "react";
import type { StreamPacer } from "@/ui/atoms/stream-reveal";
import type { RenderFences } from "./markdown/streamMarkdown";

// A row can leave the render window or move when a run completes.
export const TranscriptReaders = createContext<{
  streams: Map<string, StreamPacer>;
  fences: Map<string, RenderFences>;
  expandedPrompts: Set<string>;
} | null>(null);

/** Whether a search goes through the whole transcript, folded steps too. */
export const SearchableSteps = createContext(false);
