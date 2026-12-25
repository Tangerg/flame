import {
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { Opened } from "./address";
import type { Material, MaterialPage, Operations } from "./operations";

/**
 * A page of the opened material, at the version its link names or at the newest
 * one. The page before it stays until the next one is here.
 */
export function useMaterial(
  context: WorkbenchContext,
  operations: Operations,
  project: string,
  opened: Opened | undefined,
  head: Material | undefined,
) {
  const wanted =
    opened?.part === "materials" && head
      ? {
          id: head.id,
          revision: opened.revision ?? head.revision,
          page: opened.page ?? 1,
        }
      : undefined;
  const { value, ...reading } = useRuntimeSnapshot<MaterialPage | undefined>(
    context,
    // A version never changes, and the lists tell of a newer one.
    [],
    async (signal) =>
      wanted && operations.ask("material", { project, ...wanted }, signal),
    JSON.stringify(wanted),
  );
  return {
    ...reading,
    value:
      reading.error === undefined && value?.document.id === wanted?.id
        ? value
        : undefined,
  };
}

export type MaterialReading = ReturnType<typeof useMaterial>;
