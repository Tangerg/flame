import { createContext, useContext, useSyncExternalStore, type ReactNode } from "react";
import {
  type RuntimeCapabilityPort,
  type RuntimeServiceStatusPort,
} from "@/features/connection/application/runtimeService";
import { type RuntimeEndpoint } from "@/features/connection/application/runtimeEndpoint";
import {
  type RuntimeConnectionGeneration,
  type RuntimeProcess,
  type RuntimeStream,
} from "@/features/connection/public/services";
export interface RuntimeAccess {
  readonly capabilities: RuntimeCapabilityPort;
  readonly status: RuntimeServiceStatusPort;
  readonly endpoint: RuntimeEndpoint;
  readonly connection: Pick<
    RuntimeStream,
    "process" | "connectionGeneration" | "catalogGeneration" | "subscribeConnection"
  >;
  readonly localWorkspaceAvailable: () => boolean;
}
const RuntimeContext = createContext<RuntimeAccess | null>(null);
export function RuntimeProvider({
  value,
  children,
}: {
  value: RuntimeAccess;
  children: ReactNode;
}) {
  return <RuntimeContext value={value}>{children}</RuntimeContext>;
}
export function useRuntime(): RuntimeAccess {
  const value = useContext(RuntimeContext);
  if (!value) throw new Error("RuntimeProvider is missing");
  return value;
}

/** The Runtime process this window shows, whether or not a connection to it is up. */
export function useRuntimeProcess(): RuntimeProcess | null {
  const { connection } = useRuntime();
  return useSyncExternalStore(connection.subscribeConnection, connection.process);
}

/** The connection in use, for work that must stop with it and start again on the next one. */
export function useRuntimeCatalogGeneration(): RuntimeConnectionGeneration | null {
  const { connection } = useRuntime();
  return useSyncExternalStore(connection.subscribeConnection, connection.catalogGeneration);
}
