import { extensionPoint, type ExtensionPoint as ContractToken } from "dougong/contracts";

const taken = new Set<string>();

interface ExtensionPointSpec<T> {
  readonly id: string;
  readonly keying: "single" | "multi";
  readonly keyOf?: (item: T) => string;
  readonly normalizeKey?: (key: string) => string;
}

export interface ExtensionPoint<T> extends ExtensionPointSpec<T> {
  readonly token: ContractToken<T>;
}

export function defineExtensionPoint<T>(spec: ExtensionPointSpec<T>): ExtensionPoint<T> {
  if (taken.has(spec.id)) throw new Error(`Extension point "${spec.id}" is already defined`);
  taken.add(spec.id);
  return Object.freeze({ ...spec, token: extensionPoint<T>(spec.id) });
}
