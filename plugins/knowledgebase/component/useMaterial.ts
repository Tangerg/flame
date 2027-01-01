import {
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { Opened } from "./address";
import type { Material, MaterialPage, Operations } from "./operations";

export function useMaterial(
  context: WorkbenchContext,
  operations: Operations,
  project: string,
  opened: Opened | undefined,
  head: Material | undefined,
  refreshList: () => void,
) {
  const wanted =
    opened?.part === "materials" && head
      ? {
          id: head.id,
          revision: opened.revision ?? head.revision,
          page: opened.page ?? 1,
        }
      : undefined;
  const reading = useRuntimeSnapshot<MaterialPage | undefined>(
    context,
    [],
    async (signal) =>
      wanted && operations.ask("material", { project, ...wanted }, signal),
    {
      subject: wanted && JSON.stringify([project, wanted.id, wanted.revision]),
      refreshOn: wanted?.page,
    },
  );
  const { value, error } = reading;
  const isWanted = value?.page === wanted?.page;
  return {
    follows(id: string, page: number) {
      return wanted?.id === id && wanted.page === page && !opened?.revision;
    },
    async readLatest(id: string, page: number, signal: AbortSignal) {
      const current = await operations.ask(
        "material",
        { project, id, page },
        signal,
      );
      if (
        !signal.aborted &&
        head?.id === id &&
        current.document.revision > head.revision
      ) {
        refreshList();
      }
      return current;
    },
    error,
    loading: reading.loading,
    reload: reading.reload,
    pages: value?.pages,
    document: value?.document,
    value: isWanted && error === undefined ? value : undefined,
  };
}

export type MaterialReading = ReturnType<typeof useMaterial>;
