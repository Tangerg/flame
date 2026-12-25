import {
  useTranslator,
  type CustomThemeColors,
  type CustomThemeEditorInput,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { ColorField, Notice, SettingField } from "@flame/ui";
import { layout } from "@flame/ui/tokens.stylex";
import { useState } from "react";
import { catalogs } from "./catalogs";

const COLORS = ["bg", "fg"] as const;

export function CustomThemeEditor(
  props: PluginComponentProps<CustomThemeEditorInput>,
) {
  return props.input ? (
    <ColorEditor input={props.input} locale={props.locale} />
  ) : null;
}

function ColorEditor({
  input,
  locale,
}: {
  input: CustomThemeEditorInput;
  locale: string;
}) {
  const t = useTranslator(catalogs, locale);
  // Text could not be read in these colors. They wait for a better match.
  const [held, setHeld] = useState<CustomThemeColors>();
  const colors = held ?? input.colors;
  const { ratio, readable } = input.preview(colors);
  const choose = (next: CustomThemeColors) =>
    setHeld(input.apply(next) ? undefined : next);
  // Rounded down, a ratio below the least one never reads as that one.
  const figure = new Intl.NumberFormat(locale, {
    maximumFractionDigits: 1,
    roundingMode: "floor",
  });

  return (
    <div style={{ display: "grid", gap: layout.contentGap }}>
      {COLORS.map((name) => (
        <SettingField key={name} label={t(name)}>
          <ColorField
            pickLabel={t(`${name}.pick`)}
            value={colors[name]}
            onValueChange={(color) => choose({ ...colors, [name]: color })}
          />
        </SettingField>
      ))}
      {!readable && (
        <Notice
          status="warning"
          action={
            held
              ? { label: t("discard"), onClick: () => setHeld(undefined) }
              : { label: t("restore"), onClick: () => choose(input.defaults) }
          }
        >
          {t(held ? "held" : "low", {
            ratio: figure.format(ratio),
            minimum: figure.format(input.minimumContrast),
          })}
        </Notice>
      )}
    </div>
  );
}
