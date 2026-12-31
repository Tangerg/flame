import { deferred } from "@/ui/deferred";
import { definePlugin } from "@/extensions/definePlugin";
import { SETTINGS_PANE } from "@/features/settings/public/panes";
import { BEHAVIOR_FIELDS } from "@/features/settings/public/fieldFocus";
import { BEHAVIOR_PANE } from "@/features/settings/public/paneIDs";
import { STREAM_REVEALS } from "@/features/theme/public/appearance";

const BehaviorPane = deferred(() =>
  import(/* @flame-lazy:settings */ "@/features/settings/ui/BehaviorPane").then(
    (m) => m.BehaviorPane,
  ),
);

export default definePlugin({
  name: "flame.builtin.behavior",
  setup(ctx) {
    ctx.contributions.add(SETTINGS_PANE, {
      id: BEHAVIOR_PANE,
      label: "settings.pane.behavior",
      searchFields: [
        BEHAVIOR_FIELDS.activitySteps,
        {
          key: BEHAVIOR_FIELDS.streamReveal,
          keywords: STREAM_REVEALS.map((mode) => `settings.streamReveal.${mode}` as const),
        },
      ],
      icon: "sliders",
      group: "general",
      order: 1,
      component: BehaviorPane,
    });
  },
});
