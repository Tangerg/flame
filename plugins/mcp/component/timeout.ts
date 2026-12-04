import { MAXIMUM_MCP_HANDSHAKE_SECONDS } from "@flame/runtime-client/wire";
import {
  compareJSONNumbers,
  isJSONInteger,
  isJSONNumber,
  projectNumber,
} from "@frame/sdk/json";

export function positiveHandshakeSeconds(value: unknown): number | undefined {
  if (
    !isJSONNumber(value) ||
    !isJSONInteger(value) ||
    compareJSONNumbers(value, 0) <= 0 ||
    compareJSONNumbers(value, MAXIMUM_MCP_HANDSHAKE_SECONDS) > 0
  ) {
    return undefined;
  }
  return projectNumber(value);
}
