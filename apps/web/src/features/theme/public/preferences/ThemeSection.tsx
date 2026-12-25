import { SYSTEM_THEME } from "@/features/theme/kit/appearance";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { type Scheme } from "@/lib/appearance";
import { type ColorThemeSpec } from "@/features/theme/public/types";
import { Select, SettingField } from "@flame/ui";
import { labelText, useT } from "@/lib/i18n/index";
import { COLOR_THEME } from "@/features/theme/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { DEFAULT_ACCENT } from "@/features/theme/public/appearance";
import { solidFill } from "@/features/theme/kit/scale";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { corner, radius, space } from "@flame/ui/tokens.stylex";
// A theme paints over its scheme's built-in theme, the one the System choice paints.
function schemeTokens(themes: readonly ColorThemeSpec[], scheme: Scheme) {
  return themes.find((spec) => spec.id === scheme)?.tokens;
}

function previewTokens(spec: ColorThemeSpec, themes: readonly ColorThemeSpec[]) {
  const tokens = { ...schemeTokens(themes, spec.scheme), ...spec.tokens };
  return {
    bg: tokens.background,
    surface: tokens.surface,
    accent: tokens.accent ?? solidFill(DEFAULT_ACCENT),
  };
}

const th = stylex.create({
  swatch: {
    position: "relative",
    display: "block",
    height: space.s4,
    width: space.s6,
    flexShrink: 0,
    overflow: "hidden",
    borderRadius: radius.step2xs,
  },
  swatchPane: {
    position: "absolute",
    insetInline: "3px",
    top: "3px",
    bottom: "2px",
    borderRadius: "max(0px, calc(var(--shape-2xs) - 3px))",
  },
  swatchDot: {
    position: "absolute",
    bottom: "2px",
    right: "2px",
    height: space.s1,
    width: space.s1,
  },
  half: { position: "absolute", insetBlock: 0, width: "50%" },
  halfStart: { left: 0 },
  halfEnd: { right: 0 },
});

function ThemeSwatch({
  bg,
  surface,
  accent,
}: {
  bg: string | undefined;
  surface: string | undefined;
  accent: string;
}) {
  return (
    <span
      className={clsx("media-edge", stylex.props(th.swatch).className)}
      style={{ background: bg }}
    >
      <span {...stylex.props(th.swatchPane)} style={{ background: surface }} />
      <span {...stylex.props(th.swatchDot, corner.pill)} style={{ background: accent }} />
    </span>
  );
}

function SystemSwatch({ themes }: { themes: readonly ColorThemeSpec[] }) {
  return (
    <span {...stylex.props(th.swatch)}>
      <span
        {...stylex.props(th.half, th.halfStart)}
        style={{ background: schemeTokens(themes, "dark")?.background }}
      />
      <span
        {...stylex.props(th.half, th.halfEnd)}
        style={{ background: schemeTokens(themes, "light")?.background }}
      />
    </span>
  );
}

export function ThemeSection() {
  const t = useT();
  const field = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.theme);
  const themes = useExtensionPoint(COLOR_THEME);
  const theme = useAppearance((s) => s.theme);
  const { setTheme } = useAppearanceEdit();

  return (
    <SettingField label={field.label}>
      <Select
        ref={field.ref}
        value={themes.some(({ id }) => id === theme) ? theme : SYSTEM_THEME}
        onValueChange={setTheme}
        options={[
          {
            value: SYSTEM_THEME,
            label: t("settings.theme.system"),
            preview: <SystemSwatch themes={themes} />,
          },
          ...themes.map((spec) => ({
            value: spec.id,
            label: labelText(spec.label, t),
            preview: <ThemeSwatch {...previewTokens(spec, themes)} />,
          })),
        ]}
        search={{ label: t("settings.theme.search"), empty: t("settings.theme.search.none") }}
      />
    </SettingField>
  );
}
