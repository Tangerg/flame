import { useEffect, useRef, useState } from "react";
import type { Match, Operations } from "./operations";

/** As many as the knowledge base finds at once. */
const MAX_MATCHES = 8;

/** A search in what the materials say. Every search asks the embedding model. */
export function useContents(operations: Operations, project: string) {
  const [asked, setAsked] = useState<{
    query: string;
    matches?: readonly Match[];
    error?: unknown;
  }>();
  const running = useRef<AbortController>(undefined);
  useEffect(() => () => running.current?.abort(), []);
  return {
    ...asked,
    async search(query: string) {
      running.current?.abort();
      const { signal } = (running.current = new AbortController());
      setAsked({ query });
      try {
        const matches = await operations.ask(
          "search",
          { project, query, limit: MAX_MATCHES },
          signal,
        );
        if (!signal.aborted) setAsked({ query, matches });
      } catch (error) {
        if (!signal.aborted) setAsked({ query, error });
      }
    },
  };
}

export type Contents = ReturnType<typeof useContents>;
