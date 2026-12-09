import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { BEHAVIOR_FIELDS } from "@/features/settings/public/fieldFocus";
import { BEHAVIOR_PANE } from "@/features/settings/public/paneIDs";
import { STREAM_REVEALS } from "@/features/theme/public/appearance";

const BehaviorPane = lazy(() =>
  import(/* @flame-lazy:settings */ "@/features/settings/ui/BehaviorPane").then(
    ({ BehaviorPane }) => ({ default: BehaviorPane }),
  ),
);

export default definePlugin({
  name: "flame.builtin.behavior",
  setup(ctx) {
    registerSettingsPane(ctx.contributions, {
      id: BEHAVIOR_PANE,
      label: "settings.pane.behavior",
      description: "settings.behavior.scope",
      searchFields: [
        BEHAVIOR_FIELDS.activitySteps,
        {
          key: BEHAVIOR_FIELDS.streamReveal,
          keywords: STREAM_REVEALS.map((mode) => `settings.streamReveal.${mode}` as const),
        },
      ],
      group: "general",
      order: 1,
      component: BehaviorPane,
    });
  },
});
