import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { APPEARANCE_FIELDS } from "@/features/settings/public/fieldFocus";
import { APPEARANCE_PANE } from "@/features/settings/public/paneIDs";
import { type MessageKey } from "@/lib/i18n/index";
import {
  DENSITY_OPTIONS,
  LAYOUT_OPTIONS,
  MOTION_OPTIONS,
  RADIUS_OPTIONS,
} from "@/features/theme/public/preferences/shapeMotionOptions";

const searchOptions: Partial<Record<MessageKey, readonly { label: MessageKey }[]>> = {
  [APPEARANCE_FIELDS.layout]: LAYOUT_OPTIONS,
  [APPEARANCE_FIELDS.density]: DENSITY_OPTIONS,
  [APPEARANCE_FIELDS.corners]: RADIUS_OPTIONS,
  [APPEARANCE_FIELDS.motion]: MOTION_OPTIONS,
};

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
      searchFields: Object.values(APPEARANCE_FIELDS).map((key) => {
        const options = searchOptions[key];
        return options ? { key, keywords: options.map(({ label }) => label) } : key;
      }),
      group: "general",
      order: 0,
      component: AppearancePane,
    });
  },
});
