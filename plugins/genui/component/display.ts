import { createContext, useContext, useSyncExternalStore } from "react";
import type { createComponentImplementation } from "@a2ui/react";
import type { ComponentApi } from "@a2ui/web_core";
import type { imageReader } from "./imageReader";
import type { Translate } from "@flame/component-sdk";
import type { trustedComponentApis } from "../contracts/catalog";
import type { InteractionController } from "./interactionController";

export const CatalogDisplay = createContext<{
  controller?: InteractionController;
  preview: boolean;
  keyedLists?: ReadonlySet<string>;
  t: Translate;
  locale: string;
  readImage?: ReturnType<typeof imageReader>;
} | null>(null);
export function useDisplay() {
  const value = useContext(CatalogDisplay);
  if (!value) throw new Error("genui: missing captured interface");
  return value;
}

const offline = () => undefined;
const disconnected = () => offline;

export function useInteractions(external = true) {
  const { controller } = useDisplay();
  const current = external ? controller : undefined;
  useSyncExternalStore(
    current?.subscribe ?? disconnected,
    current?.snapshot ?? offline,
    current?.snapshot ?? offline,
  );
  return current;
}
export function text(value: unknown): string {
  if (typeof value !== "string")
    throw new Error("genui: expected a resolved string");
  return value;
}

export type Renderers<
  Components extends Record<string, ComponentApi> = typeof trustedComponentApis,
> = {
  [Name in keyof Components]: Parameters<
    typeof createComponentImplementation<Components[Name]>
  >[1];
};
