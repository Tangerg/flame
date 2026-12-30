import { Server } from "@flame/icons/react";
import { createContext, use } from "react";
import { Icon, type IconGlyph } from "./font-scale";
import type { IconSize } from "../icon-scale";

/** The host owns the marks of the providers it knows. */
export const ProviderGlyphContext = createContext<
  (provider: string) => IconGlyph
>(() => Server);

export function useProviderGlyph(provider: string): IconGlyph {
  return use(ProviderGlyphContext)(provider);
}

export function ProviderIcon({
  provider,
  size,
}: {
  provider: string;
  size?: IconSize;
}) {
  return <Icon glyph={useProviderGlyph(provider)} size={size} />;
}
