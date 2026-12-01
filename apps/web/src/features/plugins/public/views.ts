import { useSyncExternalStore } from "react";
import { useRuntime } from "@/features/connection/public/runtime";
import { PACKAGE_ID_PREFIX } from "@/features/plugins/adapters/packages";
import { useInstalledPlugins } from "@/features/plugins/context";

export function isInstalledViewId(id: string): boolean {
  return id.startsWith(PACKAGE_ID_PREFIX);
}

export function useInstalledViewsPending(): boolean {
  const { connection } = useRuntime();
  const generation = useSyncExternalStore(
    connection.subscribeConnection,
    connection.connectionGeneration,
    () => null,
  );
  const settlement = useInstalledPlugins().useSettlement();
  return settlement?.generation !== generation;
}
