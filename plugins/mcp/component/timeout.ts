import { MAXIMUM_MCP_HANDSHAKE_MS } from "@flame/runtime-client/wire";
import {
  compareJSONNumbers,
  isJSONInteger,
  isJSONNumber,
  projectNumber,
} from "@frame/sdk/json";

export function positiveHandshakeMs(value: unknown): number | undefined {
  if (
    !isJSONNumber(value) ||
    !isJSONInteger(value) ||
    compareJSONNumbers(value, 0) <= 0 ||
    compareJSONNumbers(value, MAXIMUM_MCP_HANDSHAKE_MS) > 0
  ) {
    return undefined;
  }
  return projectNumber(value);
}

export const defaultHandshakeMs = 30_000;
