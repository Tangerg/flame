import { useState } from "react";
import { createTranslator } from "@flame/component-sdk";
import { ColorField, ColorPalette, ColorSample, FormField, ThemeChoice } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

function swatches(locale: LabLocale) {
  const copy = foundationMessages[locale];
  return [
    { value: "#007d76", label: copy.teal },
    { value: "#235ad3", label: copy.blue },
    { value: "#8144bc", label: copy.violet },
    { value: "#cd4471", label: copy.rose },
    { value: "#b03222", label: copy.red },
    { value: "#ec8324", label: copy.orange },
    { value: "#f5cb4a", label: copy.gold },
    { value: "#589131", label: copy.green },
    { value: "#22262b", label: copy.charcoal },
    { value: "#ffffff", label: copy.white },
  ];
}

export function ThemeChoiceExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("system");
  const light = "#f1f4fa";
  const dark = "#191c23";
  const colors = swatches(locale);
  return (
    <ThemeChoice
      label={copy.theme}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        observe("theme", next);
      }}
      options={[
        { value: "system", label: copy.themeSystem, colors: { dark, light } },
        ...(variant === views.searched.id ? colors : colors.slice(0, 3)).map(
          ({ value, label }, index) => ({
            value,
            label,
            colors:
              index % 2
                ? { background: dark, surface: "#414751", accent: value }
                : { background: light, surface: "#fff", accent: value },
          }),
        ),
      ]}
      search={{ label: copy.searchTheme, empty: copy.noMatches }}
    />
  );
}

export function ColorSampleExample({ variant, locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const t = createTranslator({}, locale);
  const swatch =
    variant === views.paper.id
      ? { label: copy.white, value: "#fff" }
      : variant === views.ink.id
        ? { label: copy.charcoal, value: "#22262b" }
        : { label: copy.teal, value: "#007d76" };
  return (
    <ColorSample
      name={swatch.label}
      value={swatch.value}
      labels={{ copyHex: copy.copyHex, copyRgb: copy.copyRgb, copied: t("common.copied") }}
    />
  );
}

export function ColorPaletteExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(variant === views.custom.id ? "#A45227" : "#007D76");
  const options = swatches(locale);
  return (
    <ColorPalette
      label={copy.color}
      hexLabel={copy.hexValue}
      pickLabel={copy.pickColor}
      value={value}
      options={variant === views.wrapped.id ? options : options.slice(0, 4)}
      onValueChange={(next) => {
        setValue(next);
        observe("valueChange", next);
      }}
    />
  );
}

export function ColorFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("#0f1117");
  return (
    <FormField
      label={copy.color}
      error={variant === views.invalid.id ? copy.colorUnreadable : undefined}
    >
      <ColorField
        pickLabel={copy.pickColor}
        disabled={variant === views.disabled.id}
        value={value}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      />
    </FormField>
  );
}
