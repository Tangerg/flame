import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { BEHAVIOR_FIELDS } from "@/features/settings/public/fieldFocus";
import { BEHAVIOR_PANE } from "@/features/settings/public/paneIDs";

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
      keywords: ["settings.streamReveal.smooth", "settings.streamReveal.typewriter"],
      searchFields: Object.values(BEHAVIOR_FIELDS),
      group: "general",
      order: 1,
      component: BehaviorPane,
    });
  },
});
