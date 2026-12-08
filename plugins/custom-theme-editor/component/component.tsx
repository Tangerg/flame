import {
  useTranslator,
  type CustomThemeColors,
  type CustomThemeEditorInput,
  type PluginComponentProps,
} from "@flame/component-sdk";
import { Button, ColorPickerInput } from "@flame/ui";
import {
  color,
  font,
  fontSize,
  layout,
  motion,
  radius,
  space,
  surface,
} from "@flame/ui/tokens.stylex";
import { useId, useState, type CSSProperties } from "react";
import { catalogs } from "./catalogs";

const styles = {
  row: {
    position: "relative",
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: layout.contentGap,
    flexWrap: "wrap",
    minWidth: 0,
    borderRadius: radius.card,
    paddingInline: space.s3,
    paddingBlock: space.s1_5,
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
    color: color.muted,
    fontSize: fontSize.uiMd,
  },
  swatchLine: { display: "inline-flex", alignItems: "center", gap: space.s2 },
  hex: {
    fontFamily: font.mono,
    textTransform: "uppercase",
    color: color.foreground,
  },
  chip: {
    height: space.s4_5,
    width: space.s4_5,
    border: `var(--hairline-width) solid ${surface.border}`,
    borderRadius: "999px",
    backgroundClip: "padding-box",
  },
  grid: { display: "grid", width: "20rem", maxWidth: "100%", gap: space.s3 },
  preview: {
    margin: 0,
    padding: space.s4,
    borderRadius: radius.card,
    overflowWrap: "anywhere",
    fontSize: fontSize.uiMd,
  },
  feedback: {
    display: "grid",
    gap: space.s1,
    color: color.muted,
    fontSize: fontSize.uiSm,
  },
  invalid: { color: color.dangerSoftForeground },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    minWidth: 0,
  },
} satisfies Record<string, CSSProperties>;

const rowBackground = `
[data-slot="custom-theme-color"] { background-color: ${surface.surfaceTertiary}; }
@media (hover: hover) {
  [data-slot="custom-theme-color"]:hover { background-color: ${surface.surfaceTertiaryHover}; }
}
`;

function ColorRow({
  label,
  value,
  onChange,
  description,
}: {
  label: string;
  value: string;
  onChange: (hex: string) => void;
  description: string;
}) {
  return (
    <div data-focus-proxy="" data-slot="custom-theme-color" style={styles.row}>
      <span>{label}</span>
      <span style={styles.swatchLine}>
        <span style={styles.hex}>{value}</span>
        <span style={{ ...styles.chip, backgroundColor: value }} />
        <ColorPickerInput
          aria-label={label}
          aria-describedby={description}
          value={value}
          onValueChange={onChange}
        />
      </span>
    </div>
  );
}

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
  const feedbackId = useId();
  const [draft, setDraft] = useState<CustomThemeColors>();
  const colors = draft ?? input.colors;
  const changed =
    colors.bg.toLowerCase() !== input.colors.bg.toLowerCase() ||
    colors.fg.toLowerCase() !== input.colors.fg.toLowerCase();
  const preview = input.preview(colors);
  const applied = changed ? input.preview(input.colors) : preview;
  const ratio = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(Math.floor(preview.ratio * 100) / 100);
  const minimum = new Intl.NumberFormat(locale).format(input.minimumContrast);

  const apply = (colors: CustomThemeColors) => {
    if (input.apply(colors)) setDraft(undefined);
  };

  return (
    <div role="group" aria-labelledby={input.labelId} style={styles.grid}>
      <style>{rowBackground}</style>
      <ColorRow
        label={t("bg")}
        value={colors.bg}
        onChange={(bg) => setDraft({ ...colors, bg })}
        description={feedbackId}
      />
      <ColorRow
        label={t("fg")}
        value={colors.fg}
        onChange={(fg) => setDraft({ ...colors, fg })}
        description={feedbackId}
      />
      <figure
        aria-label={t("preview")}
        style={{
          ...styles.preview,
          backgroundColor: colors.bg,
          color: colors.fg,
        }}
      >
        {t("sample")}
      </figure>
      <div id={feedbackId} role="status" style={styles.feedback}>
        <span>{t("contrast", { ratio })}</span>
        {!preview.readable && (
          <span style={styles.invalid}>{t("minimum", { ratio: minimum })}</span>
        )}
      </div>
      <div style={styles.actions}>
        <Button
          variant="primary"
          disabled={!changed || !preview.readable}
          focusableWhenDisabled
          aria-describedby={feedbackId}
          onClick={() => apply(colors)}
        >
          {t("apply")}
        </Button>
        <Button
          disabled={!changed}
          focusableWhenDisabled
          onClick={() => setDraft(undefined)}
          variant="ghost"
        >
          {t("discard")}
        </Button>
        <Button
          variant={applied.readable ? "ghost" : "primary"}
          onClick={() => apply(input.defaults)}
        >
          {t("restore")}
        </Button>
      </div>
    </div>
  );
}
