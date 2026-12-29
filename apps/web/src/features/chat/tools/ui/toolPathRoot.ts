import { createContext, use } from "react";

/**
 * Models pass paths absolute or relative; a row names them from the folder its Session works in.
 */
export const ToolPathRoot = createContext<string | undefined>(undefined);

export function useToolPathRoot(): string | undefined {
  return use(ToolPathRoot);
}
