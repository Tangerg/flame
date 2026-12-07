import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { APPEARANCE_FIELDS } from "@/features/settings/public/fieldFocus";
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
      description: "settings.appearance.scope",
      keywords: [
        "settings.appearance.colors",
        "settings.appearance.typography",
        "settings.appearance.interaction",
        "settings.customColors",
      ],
      searchFields: Object.values(APPEARANCE_FIELDS),
      group: "general",
      order: 0,
      component: AppearancePane,
    });
  },
});
