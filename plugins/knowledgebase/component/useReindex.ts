import { useState } from "react";
import type { Material } from "./operations";
import type { CommandState } from "./useCommand";

/** Indexes the materials again for the embedding model that is set now. */
export function useReindex(
  command: CommandState,
  materials: readonly Material[],
) {
  const [done, setDone] = useState<number>();
  return {
    /** How many of them are ready, while it runs. */
    done,
    total: materials.length,
    /** Another command has to end first. */
    isHeld: command.busy,
    async start(then: () => void) {
      let space: string | undefined;
      for (const [index, material] of materials.entries()) {
        setDone(index);
        // The first answer tells which ones the current model has indexed.
        if (material.space === space) continue;
        const header = await command.send("reindex", {
          id: material.id,
          expectedRevision: material.revision,
        });
        if (!header) return setDone(undefined);
        space = header.space;
      }
      setDone(undefined);
      then();
    },
  };
}

export type Reindexing = ReturnType<typeof useReindex>;
