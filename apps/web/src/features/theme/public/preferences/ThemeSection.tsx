import { SYSTEM_THEME } from "@/features/theme/kit/appearance";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { type ReactNode } from "react";
import { type Scheme } from "@/lib/appearance";
import { type ColorThemeSpec } from "@/features/theme/public/types";
import { DropdownMenu } from "@/ui/index";
import { SelectTrigger } from "@/ui/index";
import { vocab } from "@flame/ui";
import { labelText, useT } from "@/lib/i18n/index";
import { COLOR_THEME } from "@/features/theme/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { DEFAULT_ACCENT } from "@/features/theme/public/appearance";
import { solidFill } from "@/features/theme/kit/scale";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { SettingRow } from "@/ui/settings/SettingRow";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";
import { color, corner, radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
// A theme paints over its scheme's built-in theme, the one the System choice paints.
function schemeTokens(themes: readonly ColorThemeSpec[], scheme: Scheme) {
  return themes.find((spec) => spec.id === scheme)?.tokens;
}

function previewTokens(spec: ColorThemeSpec, themes: readonly ColorThemeSpec[]) {
  const tokens = { ...schemeTokens(themes, spec.scheme), ...spec.tokens };
  return {
    bg: tokens["color-bg"],
    surface: tokens["color-surface"],
    accent: tokens["color-accent"] ?? solidFill(DEFAULT_ACCENT),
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
  name: { color: color.fg },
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
        style={{ background: schemeTokens(themes, "dark")?.["color-bg"] }}
      />
      <span
        {...stylex.props(th.half, th.halfEnd)}
        style={{ background: schemeTokens(themes, "light")?.["color-bg"] }}
      />
    </span>
  );
}

function ThemeItem({ swatch, label, value }: { swatch: ReactNode; label: string; value: string }) {
  return (
    <DropdownMenu.RadioItem value={value} label={label} layout="pickWide">
      {swatch}
      <span {...stylex.props(th.name, vocab.truncate, typeStep.uiMd)}>{label}</span>
      <DropdownMenu.RadioCheck size="sm" />
    </DropdownMenu.RadioItem>
  );
}

export function ThemeSection() {
  const t = useT();
  const field = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.theme);
  const themes = useExtensionPoint(COLOR_THEME);
  const theme = useAppearance((s) => s.theme);
  const { setTheme } = useAppearanceEdit();

  const isSystem = theme === SYSTEM_THEME;
  const activeSpec = themes.find((s) => s.id === theme);
  const triggerLabel =
    isSystem || !activeSpec ? t("settings.theme.system") : labelText(activeSpec.label, t);
  const triggerSwatch =
    isSystem || !activeSpec ? (
      <SystemSwatch themes={themes} />
    ) : (
      <ThemeSwatch {...previewTokens(activeSpec, themes)} />
    );

  return (
    <SettingRow label={field.label}>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger
          render={
            <SelectTrigger
              ref={field.ref}
              label={triggerLabel}
              leading={triggerSwatch}
              purpose={field.label}
            />
          }
        />
        <DropdownMenu.Content align="start" sideOffset={4}>
          <DropdownMenu.RadioGroup value={theme} onValueChange={(id) => setTheme(id)}>
            <ThemeItem
              swatch={<SystemSwatch themes={themes} />}
              label={t("settings.theme.system")}
              value={SYSTEM_THEME}
            />
            {themes.map((spec) => (
              <ThemeItem
                key={spec.id}
                swatch={<ThemeSwatch {...previewTokens(spec, themes)} />}
                label={labelText(spec.label, t)}
                value={spec.id}
              />
            ))}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Root>
    </SettingRow>
  );
}
