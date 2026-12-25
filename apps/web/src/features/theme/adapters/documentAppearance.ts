import { type StoreApi } from "zustand";
import {
  type AppLayout,
  type AppearancePreference,
  type ColorThemeId,
  type VisualStyleId,
  SYSTEM_THEME,
} from "@/features/theme/kit/appearance";
import { type AppearancePublisher } from "@/lib/appearance";
import { densityCssVariables } from "@/features/theme/kit/density";
import { fontStack } from "@/features/theme/kit/fontStack";
import { productIconScaleCssVariables } from "@/lib/productIconScale";
import { uiTypeLadderCssVariables } from "@/features/theme/kit/typeLadder";
import { paperTextureImage } from "@/features/theme/kit/paperTexture";
import { COLOR_THEME, VISUAL_STYLE } from "@/features/theme/public/extensionPoints";
import { contributionsTo } from "@/extensions/kernel";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { depthStep } from "@/features/theme/kit/tokens";
import { visualStyleMotionTokens } from "@/features/theme/visualStyles/tokens";
import { resolveThemeScheme } from "@/features/theme/application/themeScheme";
import { type SystemAppearance } from "@/features/theme/application/systemAppearance";
import { forgetThemePaint, rememberThemePaint } from "@/features/theme/adapters/themePaint";
type UiEffectStore<T extends AppearancePreference> = Pick<StoreApi<T>, "getState" | "subscribe">;

const documentPainters = new WeakMap<Document, () => void>();

// The preference settings each document paint reads; a change to any repaints it.
const COLOR_SETTINGS = ["theme", "accent", "contrast"] as const;
const PAPER_SETTINGS = ["paperTexture", "paperTextureStrength", "theme"] as const;
const FONT_SETTINGS = ["uiFont", "codeFont", "fontSize", "codeFontSize", "fontSmoothing"] as const;
const SHAPE_SETTINGS = ["density", "radiusScale", "motionScale"] as const;

export function installDocumentAppearance<T extends AppearancePreference>(
  document: Document,
  window: Window,
  store: UiEffectStore<T>,
  system: SystemAppearance,
  appearance: AppearancePublisher,
): () => void {
  documentPainters.get(document)?.();
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
  function replaceTokens(previous: string[], tokens: Record<string, string>): string[] {
    const root = document.documentElement;
    for (const property of previous) root.style.removeProperty(property);
    const next: string[] = [];
    for (const [name, value] of Object.entries(tokens)) {
      const property = `--${name}`;
      root.style.setProperty(property, value);
      next.push(property);
    }
    return next;
  }

  let appliedColorTokens: string[] = [];

  let appliedStyleTokens: string[] = [];

  function applyColorTheme(theme: ColorThemeId, contrast: number): void {
    const root = document.documentElement;
    const scheme = resolveThemeScheme(system, theme);
    const spec = lookupExtensionByKey(COLOR_THEME, theme === SYSTEM_THEME ? scheme : theme);

    root.dataset.theme = scheme;

    appliedColorTokens = replaceTokens(appliedColorTokens, {
      ...spec?.tokens,
      "depth-step": depthStep(scheme, contrast),
    });

    appearance.publishScheme(scheme);
    const background = window.getComputedStyle(root).getPropertyValue("--background").trim();
    root.style.backgroundColor = background;
    if (spec && theme !== SYSTEM_THEME)
      rememberThemePaint(() => window.localStorage, theme, scheme, background);
    else forgetThemePaint(() => window.localStorage);
  }

  function applyVisualStyle(id: VisualStyleId): void {
    const root = document.documentElement;
    const spec =
      lookupExtensionByKey(VISUAL_STYLE, id) ?? lookupExtensionByKey(VISUAL_STYLE, "flame");
    const motionTokens = spec ? visualStyleMotionTokens(spec.motion) : {};
    appliedStyleTokens = replaceTokens(appliedStyleTokens, { ...spec?.tokens, ...motionTokens });
    if (spec) appearance.publishVisualStyleMotion(spec.motion);
    root.dataset.visualStyle = spec?.id ?? "flame";
  }

  function applyLayout(layout: AppLayout): void {
    document.documentElement.dataset.layout = layout;
  }

  function applyFonts(
    uiFont: string,
    codeFont: string,
    fontSize: number | null,
    codeFontSize: number | null,
    fontSmoothing: boolean,
  ): void {
    const root = document.documentElement;
    root.style.setProperty("-webkit-font-smoothing", fontSmoothing ? "antialiased" : "auto");

    root.style.setProperty("--font-sans", uiFont ? fontStack(uiFont, "sans") : "");
    root.style.setProperty("--font-reading-han", uiFont ? "var(--font-sans)" : "");
    root.style.setProperty("--font-mono", codeFont ? fontStack(codeFont, "mono") : "");

    for (const [property, value] of Object.entries({
      ...uiTypeLadderCssVariables(fontSize),
      ...productIconScaleCssVariables(fontSize),
      ...(codeFontSize === null ? {} : { "--fs-code": `${codeFontSize}px` }),
    })) {
      root.style.setProperty(property, value);
    }
    const computed = window.getComputedStyle(root);
    const pixels = (property: string) => Number.parseFloat(computed.getPropertyValue(property));
    appearance.publishTypography(fontSize, pixels("--fs-code"), {
      fontFamily: computed.getPropertyValue("--font-sans").trim(),
      fontFamilyMono: computed.getPropertyValue("--font-mono").trim(),
      fontSize: pixels("--fs-prose"),
    });
  }

  function applyShape(density: string, radiusScale: number, motionScale: number): void {
    const root = document.documentElement;
    for (const [property, value] of Object.entries(densityCssVariables(density))) {
      root.style.setProperty(property, value);
    }
    root.style.setProperty("--radius-scale", String(radiusScale));
    applyMotion(motionScale);
  }

  function applyMotion(preferredScale: number): void {
    const root = document.documentElement;
    const motionScale = reducedMotion.matches ? 0 : preferredScale;
    root.style.setProperty("--motion-scale", String(motionScale));
    appearance.publishMotionScale(motionScale);
    if (motionScale === 0) root.setAttribute("data-motion", "off");
    else root.removeAttribute("data-motion");
  }

  function applyPaperTexture(preference: AppearancePreference): void {
    const root = document.documentElement;
    if (preference.paperTexture === "off") root.removeAttribute("data-paper-texture");
    else root.dataset.paperTexture = preference.paperTexture;
    root.style.setProperty(
      "--surface-texture",
      paperTextureImage(
        preference.paperTexture,
        preference.paperTextureStrength,
        resolveThemeScheme(system, preference.theme),
      ),
    );
  }

  const initial = store.getState();
  applyColorTheme(initial.theme, initial.contrast);
  applyVisualStyle(initial.visualStyle);
  applyLayout(initial.layout);
  applyFonts(
    initial.uiFont,
    initial.codeFont,
    initial.fontSize,
    initial.codeFontSize,
    initial.fontSmoothing,
  );
  applyShape(initial.density, initial.radiusScale, initial.motionScale);
  applyPaperTexture(initial);

  const unsubscribeUi = store.subscribe((state, previous) => {
    const changed = (keys: readonly (keyof AppearancePreference)[]) =>
      keys.some((key) => state[key] !== previous[key]);
    if (changed(COLOR_SETTINGS)) {
      applyColorTheme(state.theme, state.contrast);
      applyVisualStyle(state.visualStyle);
    } else if (changed(["visualStyle"])) {
      applyVisualStyle(state.visualStyle);
    }
    if (changed(["layout"])) applyLayout(state.layout);
    if (changed(PAPER_SETTINGS)) applyPaperTexture(state);
    if (changed(FONT_SETTINGS)) {
      applyFonts(
        state.uiFont,
        state.codeFont,
        state.fontSize,
        state.codeFontSize,
        state.fontSmoothing,
      );
    }
    if (changed(SHAPE_SETTINGS)) applyShape(state.density, state.radiusScale, state.motionScale);
  });

  const repaintTheme = () => {
    const current = store.getState();
    applyColorTheme(current.theme, current.contrast);
    applyVisualStyle(current.visualStyle);
    applyPaperTexture(current);
  };
  const unsubscribeThemes = contributionsTo(COLOR_THEME).subscribe(repaintTheme);
  const unsubscribeStyles = contributionsTo(VISUAL_STYLE).subscribe(() =>
    applyVisualStyle(store.getState().visualStyle),
  );

  const unsubscribeScheme = system.subscribe(() => {
    if (store.getState().theme === SYSTEM_THEME) repaintTheme();
  });

  const onReducedMotionChange = () => applyMotion(store.getState().motionScale);
  reducedMotion.addEventListener("change", onReducedMotionChange);

  let disposed = false;
  const dispose = () => {
    if (disposed) return;
    disposed = true;
    reducedMotion.removeEventListener("change", onReducedMotionChange);
    unsubscribeScheme();
    unsubscribeStyles();
    unsubscribeThemes();
    unsubscribeUi();
    if (documentPainters.get(document) !== dispose) return;
    documentPainters.delete(document);
    replaceTokens(appliedColorTokens, {});
    replaceTokens(appliedStyleTokens, {});
  };
  documentPainters.set(document, dispose);
  return dispose;
}
