import {
  createContext,
  createElement,
  useContext,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { normalizeUiFontSize, UI_FONT_SIZE_DEFAULT_PX } from "@flame/ui/typography";
import { DEFAULT_MOTION, type VisualStyleMotion } from "./visualStyleMotion";

export const COLOR_SCHEMES = ["light", "dark"] as const;
export type Scheme = (typeof COLOR_SCHEMES)[number];

export interface ReadingTypography {
  readonly fontFamily: string;
  readonly fontFamilyMono: string;
  readonly fontSize: number;
}

interface AppearanceSnapshot {
  scheme: Scheme;
  motionScale: number;
  motion: VisualStyleMotion;
  uiFontSize: number;
  codeFontSize: number;
  readingTypography: ReadingTypography | null;
}

export interface AppearanceProjection {
  read(): AppearanceSnapshot;
  subscribe(listener: () => void): () => void;
}

export function createAppearanceProjection() {
  let current: AppearanceSnapshot = {
    scheme: "dark",
    motionScale: 1,
    motion: DEFAULT_MOTION,
    uiFontSize: UI_FONT_SIZE_DEFAULT_PX,
    codeFontSize: UI_FONT_SIZE_DEFAULT_PX,
    readingTypography: null,
  };
  const listeners = new Set<() => void>();
  function update(patch: Partial<AppearanceSnapshot>) {
    current = { ...current, ...patch };
    for (const listener of listeners) {
      listener();
    }
  }
  return {
    read: () => current,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    publishScheme(next: Scheme) {
      if (next !== current.scheme) update({ scheme: next });
    },
    publishTypography(value: number | null, codeFontSize: number, reading: ReadingTypography) {
      const uiFontSize = normalizeUiFontSize(value);
      const previous = current.readingTypography;
      const readingTypography =
        previous?.fontFamily === reading.fontFamily &&
        previous.fontFamilyMono === reading.fontFamilyMono &&
        previous.fontSize === reading.fontSize
          ? previous
          : reading;
      if (
        uiFontSize !== current.uiFontSize ||
        codeFontSize !== current.codeFontSize ||
        readingTypography !== previous
      ) {
        update({ uiFontSize, codeFontSize, readingTypography });
      }
    },
    publishMotionScale(next: number) {
      if (next !== current.motionScale) update({ motionScale: next });
    },
    publishVisualStyleMotion(next: VisualStyleMotion) {
      if (next !== current.motion) update({ motion: next });
    },
  };
}

export type AppearancePublisher = ReturnType<typeof createAppearanceProjection>;

const AppearanceContext = createContext<AppearanceProjection | null>(null);

export function AppearanceProvider({
  value,
  children,
}: {
  value: AppearanceProjection;
  children: ReactNode;
}) {
  return createElement(AppearanceContext, { value }, children);
}

export function useAppearanceProjection(): AppearanceProjection {
  const value = useContext(AppearanceContext);
  if (!value) throw new Error("AppearanceProvider is missing");
  return value;
}

export function useScheme(): Scheme {
  const appearance = useAppearanceProjection();
  return useSyncExternalStore(appearance.subscribe, () => appearance.read().scheme);
}

export function useUiFontSize(): number {
  const appearance = useAppearanceProjection();
  return useSyncExternalStore(appearance.subscribe, () => appearance.read().uiFontSize);
}

export function useCodeFontSize(): number {
  const appearance = useAppearanceProjection();
  return useSyncExternalStore(appearance.subscribe, () => appearance.read().codeFontSize);
}

export function useReadingTypography(): ReadingTypography | null {
  const appearance = useAppearanceProjection();
  return useSyncExternalStore(appearance.subscribe, () => appearance.read().readingTypography);
}

export function useMotionScale(): number {
  const appearance = useAppearanceProjection();
  return useSyncExternalStore(appearance.subscribe, () => appearance.read().motionScale);
}
