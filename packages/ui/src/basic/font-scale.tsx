import type { IconProps } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  createContext,
  useContext,
  type ComponentType,
  type ReactNode,
} from "react";
import { normalizeUiFontSize, UI_FONT_SIZE_DEFAULT_PX } from "../typography";
import { iconSizePx, type IconSize } from "../icon-scale";

export type IconGlyph = ComponentType<IconProps>;
const FontScale = createContext(UI_FONT_SIZE_DEFAULT_PX);

const styles = stylex.create({ full: { opacity: 1 } });

export function FontScaleProvider({
  fontSize,
  children,
}: {
  fontSize: number;
  children: ReactNode;
}) {
  return (
    <FontScale value={normalizeUiFontSize(fontSize)}>{children}</FontScale>
  );
}

export function Icon({
  glyph: Glyph,
  size = "md",
  ink = "soft",
  className,
  ...props
}: Omit<IconProps, "size"> & {
  glyph: IconGlyph;
  size?: IconSize | number;
  /** In a button a glyph is softer than the words unless it replaces them. */
  ink?: "soft" | "full";
}) {
  const fontSize = useFontSize();
  return (
    <Glyph
      {...props}
      className={
        ink === "full"
          ? clsx(stylex.props(styles.full).className, className)
          : className
      }
      size={typeof size === "number" ? size : iconSizePx(size, fontSize)}
    />
  );
}

export function useFontSize(): number {
  return useContext(FontScale);
}
