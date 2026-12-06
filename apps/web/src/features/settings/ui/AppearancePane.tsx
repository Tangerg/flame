import * as stylex from "@stylexjs/stylex";
import { layout } from "@flame/ui/tokens.stylex";
import { PanelSection } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { SettingsGroup } from "@/ui/settings/SettingsGroup";
import { AccentSection } from "@/features/theme/public/preferences/AccentSection";
import { ContrastSection } from "@/features/theme/public/preferences/ContrastSection";
import { Slot } from "@/extensions/host/Slot";
import { FontSection } from "@/features/theme/public/preferences/FontSection";
import { LanguageSection } from "@/features/i18n/public/LanguageSection";
import { PaperTextureSection } from "@/features/theme/public/preferences/PaperTextureSection";
import { ShapeMotionSection } from "@/features/theme/public/preferences/ShapeMotionSection";
import { ThemeSection } from "@/features/theme/public/preferences/ThemeSection";
const styles = stylex.create({
  fields: {
    display: "flex",
    flexDirection: "column",
    gap: layout.sectionGap,
    minWidth: 0,
    "--setting-row-padding": layout.controlGap,
    "--setting-row-columns": "clamp(11rem, 42%, 14rem) minmax(0, 1fr)",
    "--setting-row-control-align": "start",
  },
});

export function AppearancePane() {
  const t = useT();
  return (
    <div {...stylex.props(styles.fields)}>
      <PanelSection title={t("settings.appearance.colors")}>
        <SettingsGroup>
          <ThemeSection />
          <Slot name="settings.appearance.customColors" />
          <AccentSection />
          <ContrastSection />
          <PaperTextureSection />
        </SettingsGroup>
      </PanelSection>
      <PanelSection title={t("settings.appearance.typography")}>
        <SettingsGroup>
          <FontSection />
          <LanguageSection />
        </SettingsGroup>
      </PanelSection>
      <PanelSection title={t("settings.appearance.interaction")}>
        <SettingsGroup>
          <ShapeMotionSection />
        </SettingsGroup>
      </PanelSection>
    </div>
  );
}
