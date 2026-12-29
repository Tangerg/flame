import { isAbsolute } from "node:path";
import wire from "./protocol.generated.json";

function directory(variable: string): string {
  const path = process.env[variable];
  if (!path || !isAbsolute(path)) {
    throw new Error(`plugin: ${variable} must name an absolute directory`);
  }
  return path;
}

/** The installed files of the plugin. */
export function packageDirectory(): string {
  return directory(wire.constants.rootVariable);
}

/** The directory that Runtime keeps for the data of the installed plugin. */
export function dataDirectory(): string {
  return directory(wire.constants.dataVariable);
}
