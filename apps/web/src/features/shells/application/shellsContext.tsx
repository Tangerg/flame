import { createContext, useContext, type ReactNode } from "react";
import type { ShellsAccess } from "./shellsAccess";

const ShellsContext = createContext<ShellsAccess | null>(null);

export function ShellsProvider({ value, children }: { value: ShellsAccess; children: ReactNode }) {
  return <ShellsContext value={value}>{children}</ShellsContext>;
}

export function useShellsAccess(): ShellsAccess {
  const value = useContext(ShellsContext);
  if (!value) throw new Error("ShellsProvider is missing");
  return value;
}
