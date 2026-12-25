import { useEffect, useState } from "react";
import type { ComponentRef } from "@flame/runtime-client/wire";

const isStorageRefused = (error: unknown) =>
  error instanceof DOMException &&
  (error.name === "SecurityError" || error.name === "QuotaExceededError");

function read(key: string): unknown {
  try {
    return JSON.parse(localStorage.getItem(key) ?? "null");
  } catch (error) {
    if (error instanceof SyntaxError || isStorageRefused(error)) return null;
    throw error;
  }
}

function write(key: string, value: unknown) {
  try {
    if (value === undefined) localStorage.removeItem(key);
    else localStorage.setItem(key, JSON.stringify(value));
  } catch (error) {
    if (!isStorageRefused(error)) throw error;
  }
}

/**
 * State that outlasts its view, such as a text that is not sent yet. It stays on
 * this device, where only the same installation of the plugin reads it. Where
 * nothing can be stored it ends with the view. `name` is only read when the view
 * opens.
 */
export function useKeptState<T>(
  {
    component: { installationId, componentId },
  }: { component: Pick<ComponentRef, "installationId" | "componentId"> },
  name: string,
  parse: (kept: unknown) => T | undefined,
) {
  const [key] = useState(() =>
    ["flame.view", installationId, componentId, name].join("."),
  );
  const [value, setValue] = useState(() => parse(read(key)));
  useEffect(() => write(key, value), [key, value]);
  return [value, setValue] as const;
}
