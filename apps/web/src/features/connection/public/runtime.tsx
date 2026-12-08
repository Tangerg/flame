import { createContext, useContext, useSyncExternalStore, type ReactNode } from "react";
import {
  type RuntimeCapabilityPort,
  type RuntimeServiceStatusPort,
} from "@/features/connection/application/runtimeService";
import { type RuntimeEndpoint } from "@/features/connection/application/runtimeEndpoint";
import { type RuntimeConnectionGeneration, type RuntimeStream } from "@/features/connection/public/services";
export interface RuntimeAccess {
  readonly capabilities: RuntimeCapabilityPort;
  readonly status: RuntimeServiceStatusPort;
  readonly endpoint: RuntimeEndpoint;
  readonly connection: Pick<RuntimeStream, "connectionGeneration" | "subscribeConnection">;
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

export function useRuntimeGeneration(): RuntimeConnectionGeneration | null {
  const { connection } = useRuntime();
  return useSyncExternalStore(connection.subscribeConnection, connection.connectionGeneration);
}

export function runtimeName(runtime: RuntimeAccess, generation: RuntimeConnectionGeneration): string | undefined {
  const profile = runtime.endpoint.trustedRuntime();
  return profile?.endpoint === generation.endpoint && profile.store === generation.storeNamespace
    ? profile.name
    : undefined;
}
