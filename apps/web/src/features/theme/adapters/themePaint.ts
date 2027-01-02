import { formatHex, formatHex8, rgbColor } from "@/features/theme/domain/color";
import type { Scheme } from "@/lib/appearance";
import { THEME_PAINT_STORAGE_KEY } from "@/features/theme/domain/documentTheme";
import { withLocalStorage } from "@/lib/localStorage";

export function rememberThemePaint(theme: string, scheme: Scheme, background: string): void {
  const color = rgbColor(background);
  if (!color) return;
  withLocalStorage((storage) =>
    storage.setItem(
      THEME_PAINT_STORAGE_KEY,
      JSON.stringify({
        theme,
        scheme,
        background:
          color.alpha !== undefined && color.alpha < 1 ? formatHex8(color) : formatHex(color),
      }),
    ),
  );
}

export function forgetThemePaint(): void {
  withLocalStorage((storage) => storage.removeItem(THEME_PAINT_STORAGE_KEY));
}
