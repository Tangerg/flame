import * as stylex from "@stylexjs/stylex";
import type { CSSProperties } from "react";
import { color, surface } from "@flame/ui/tokens.stylex";
import { defaultAppearance } from "@/features/theme/kit/appearance";
import { paletteThemeContribution, type PaletteTheme } from "@/features/theme/kit/palette";
import { uiTypeLadderCssVariables } from "@/features/theme/kit/typeLadder";
import { addressURL, readAppearance } from "./address";

export const FAILURE_TITLE_ID = "lab-failure-title";

export const failureStyles = stylex.create({
  root: {
    boxSizing: "border-box",
    height: "100dvh",
    padding: 24,
    overflow: "auto",
    overflowWrap: "anywhere",
    backgroundColor: surface.canvas,
    color: color.foreground,
    fontFamily: "var(--font-sans)",
    fontSize: "var(--fs-ui-md)",
    lineHeight: 1.5,
  },
  heading: {
    margin: 0,
    fontSize: "var(--fs-display-sm)",
    fontWeight: 600,
    lineHeight: 1.4,
  },
  detail: {
    maxWidth: "80ch",
    marginTop: 12,
    marginBottom: 20,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    fontFamily: "var(--font-mono)",
    fontSize: "var(--fs-code)",
    lineHeight: 1.6,
  },
  recovery: {
    display: "inline-flex",
    alignItems: "center",
    minHeight: 24,
    maxWidth: "100%",
    color: color.accentSoftForeground,
    textDecoration: "underline",
    textUnderlineOffset: "0.2em",
  },
});

// Resolve semantic aliases beside the scoped request variables, rather than at the document root.
const scopedColor = stylex.createTheme(color, {
  foreground: "var(--foreground)",
  accentSoftForeground: "var(--accent-soft-foreground)",
});
const scopedSurface = stylex.createTheme(surface, {
  canvas: "var(--color-canvas)",
});
export const failureRootProps = stylex.props(failureStyles.root, scopedColor, scopedSurface);

/** A document that failed before its theme started carries the requested colours itself. */
export function failurePresentation(query: URLSearchParams) {
  const appearance = readAppearance(query);
  const scheme =
    appearance.theme === "system"
      ? window.matchMedia("(prefers-color-scheme: dark)").matches
        ? "dark"
        : "light"
      : appearance.theme;
  const preference = defaultAppearance();
  const palette: PaletteTheme = {
    id: scheme,
    label: `settings.theme.${scheme}`,
    scheme,
    palette: {},
  };
  const { tokens } = paletteThemeContribution(
    palette,
    preference.accent,
    preference.contrast,
    preference,
  );
  if (tokens === undefined) throw new Error("lab failure palette has no color tokens");
  const variables: Record<string, string> = {
    ...Object.fromEntries(Object.entries(tokens).map(([name, value]) => [`--${name}`, value])),
    ...uiTypeLadderCssVariables(appearance.fontSize),
    "--motion-scale": appearance.motion === "off" ? "0" : "1",
  };
  const style: CSSProperties = { ...variables, colorScheme: scheme };
  return {
    locale: appearance.locale,
    href: addressURL({ ...appearance, shelf: "all", storyId: null, variantId: null }),
    variables,
    scheme,
    style,
  };
}
