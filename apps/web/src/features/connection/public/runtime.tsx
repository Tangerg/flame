import { createContext, useContext, useSyncExternalStore, type ReactNode } from "react";
import type {
  RuntimeCapabilityPort,
  RuntimeServiceStatusPort,
} from "@/features/connection/application/runtimeService";
import type { RuntimeEndpoint } from "@/features/connection/application/runtimeEndpoint";
import type { RuntimeConnectionGeneration, RuntimeProcess, RuntimeStream } from "./services";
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

/** A fact of the address this window is set to, read again whenever that changes. */
export function useRuntimeEndpoint<T>(read: (endpoint: RuntimeEndpoint) => T): T {
  const { endpoint } = useRuntime();
  return useSyncExternalStore(endpoint.subscribe, () => read(endpoint));
}

/** Whether the Runtime works with the files of this computer. */
export function useOnThisComputer(): boolean {
  const { endpoint, localWorkspaceAvailable } = useRuntime();
  return useSyncExternalStore(endpoint.subscribe, localWorkspaceAvailable);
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
