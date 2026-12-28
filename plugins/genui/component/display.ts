import {
  createContext,
  useContext,
  useState,
  useSyncExternalStore,
} from "react";
import type { createComponentImplementation } from "@a2ui/react";
import type { ComponentApi, ComponentContext } from "@a2ui/web_core";
import type { imageReader } from "./imageReader";
import type { Translate } from "@flame/component-sdk";
import type { trustedComponentApis } from "../contracts/catalog";
import type { SurfaceBindings } from "../contracts/bindings";
import type { InteractionController } from "./interactionController";

type Preferences = {
  tab: number;
  expanded: boolean;
  sort: { column: number; descending: boolean } | undefined;
};

export type ViewPreferences = Map<string, Partial<Preferences>>;

export interface ActivePlayback {
  id: string;
  button: HTMLButtonElement;
  reduced: boolean;
  continuous: boolean;
}

export const CatalogDisplay = createContext<{
  controller?: InteractionController;
  activeButton?: string;
  setActiveButton: React.Dispatch<React.SetStateAction<string | undefined>>;
  bindings?: SurfaceBindings;
  readOnly: boolean;
  edit: (context: ComponentContext) => boolean;
  preferences: ViewPreferences;
  playback?: ActivePlayback;
  setPlayback: React.Dispatch<React.SetStateAction<ActivePlayback | undefined>>;
  t: Translate;
  locale: string;
  images: "loading" | "unavailable" | ReturnType<typeof imageReader>;
} | null>(null);
export function useDisplay() {
  const value = useContext(CatalogDisplay);
  if (!value) throw new Error("genui: missing captured interface");
  return value;
}

export function useChange<T>(
  context: ComponentContext,
  change: (value: T) => void,
) {
  const { edit } = useDisplay();
  return (value: T) => {
    if (edit(context)) change(value);
  };
}

// A template path identifies a position, not a stable record. Keep those
// choices mounted locally so a replacement row cannot inherit them.
export function usePreference<K extends keyof Preferences>(
  { dataContext, componentModel }: ComponentContext,
  key: K,
  initial: Preferences[K],
) {
  const { preferences } = useDisplay();
  const id = componentModel.id;
  const stable = dataContext.path === "/";
  const [value, setValue] = useState<Preferences[K]>(() =>
    stable ? (preferences.get(id)?.[key] ?? initial) : initial,
  );
  function change(next: Preferences[K]) {
    if (stable) preferences.set(id, { ...preferences.get(id), [key]: next });
    setValue(next);
  }
  return [value, change] as const;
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
export class InvalidReading extends Error {}

export function text(value: unknown): string {
  if (typeof value !== "string")
    throw new InvalidReading("genui: expected a resolved string");
  return value;
}

export type Renderers<
  Components extends Record<string, ComponentApi> = typeof trustedComponentApis,
> = {
  [Name in keyof Components]: Parameters<
    typeof createComponentImplementation<Components[Name]>
  >[1];
};
