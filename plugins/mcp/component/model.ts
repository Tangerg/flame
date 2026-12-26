import type {
  Executable,
  MCPServer,
  MCPServerTarget,
  SecretEdit,
  SecretState,
  WriteRef,
} from "@flame/runtime-client/wire";

export function directoryTarget(server: MCPServer): MCPServerTarget {
  return { server: server.name, version: server.version };
}

/** What the connection goes to. */
export const serverAddress = ({ connection }: MCPServer) =>
  connection.transport === "http"
    ? connection.url
    : connection.executable.label;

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

const configuredNames = (slots: Record<string, SecretState> = {}) =>
  Object.keys(slots).filter((name) => slots[name]?.configured);

/** Which values the Runtime keeps for the server. It never shows them again. */
export function storedSecrets(server: MCPServer | undefined) {
  const target = server?.connection;
  const http = target?.transport === "http" ? target : undefined;
  const process = target?.transport === "stdio" ? target : undefined;
  return {
    authorization: http?.authorization?.configured === true,
    headers: configuredNames(http?.headers),
    environment: configuredNames(process?.env),
  };
}
