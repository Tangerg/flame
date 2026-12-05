import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { CONTRAST_FIELD, FONT_SMOOTHING_FIELD } from "@/features/settings/public/fieldFocus";
import { APPEARANCE_PANE } from "@/features/settings/public/paneIDs";
const AppearancePane = lazy(() =>
  import(/* @flame-lazy:settings */ "@/features/settings/ui/AppearancePane").then(
    ({ AppearancePane }) => ({
      default: AppearancePane,
    }),
  ),
);

export default definePlugin({
  name: "flame.builtin.appearance",
  setup(ctx) {
    registerSettingsPane(ctx.contributions, {
      id: APPEARANCE_PANE,
      label: "settings.pane.appearance",
      keywords: [
        "settings.appearance.colors",
        "settings.appearance.typography",
        "settings.appearance.interaction",
        "settings.theme",
        "settings.accent",
        "settings.paperTexture",
        "settings.paperTexture.strength",
        "settings.customColors",
        "settings.layout",
        "settings.density",
        "settings.font.ui",
        "settings.font.code",
        "settings.font.size",
        "settings.font.codeSize",
        "settings.language.label",
        "settings.motion",
        "settings.radius",
      ],
      searchFields: [CONTRAST_FIELD, FONT_SMOOTHING_FIELD],
      group: "general",
      order: 0,
      component: AppearancePane,
    });
  },
});
