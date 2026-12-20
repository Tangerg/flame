import type {
  Executable,
  MCPServer,
  MCPServerTarget,
  SecretEdit,
  SecretState,
  WriteRef,
} from "@flame/runtime-client/wire";

export function directoryTarget(server: MCPServer): MCPServerTarget {
  return { serverId: server.id, version: server.version };
}

export function executableRef({ id, version }: Executable): WriteRef {
  return { id, version };
}

export function setSlots(
  values: Record<string, string> | undefined,
): Record<string, SecretEdit> | undefined {
  if (!values) return undefined;
  return Object.fromEntries(
    Object.entries(values).map(([name, value]) => [
      name,
      { op: "set" as const, value },
    ]),
  );
}

export function configured(server: MCPServer | undefined) {
  const target = server?.connection;
  const headers = target?.transport === "http" ? target.headers : undefined;
  const environment = target?.transport === "stdio" ? target.env : undefined;
  return {
    authorization:
      target?.transport === "http" && target.authorization?.configured === true,
    headers,
    environment,
  };
}

export function configuredNames(slots?: Record<string, SecretState>): string[] {
  return Object.keys(slots ?? {}).filter((name) => slots?.[name]?.configured);
}
