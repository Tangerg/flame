import { deferred } from "@/ui/deferred";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { APPROVALS_PANE } from "@/features/settings/public/paneIDs";
import { APPROVAL_FIELDS } from "@/features/settings/public/fieldFocus";
const ApprovalsPane = deferred(() =>
  import(/* @flame-lazy:settings */ "@/features/approvals/ui/ApprovalsPane").then(
    (m) => m.ApprovalsPane,
  ),
);

export default definePlugin({
  name: "flame.builtin.approvals-pane",
  setup(ctx) {
    registerSettingsPane(ctx.contributions, {
      id: APPROVALS_PANE,
      label: "settings.pane.approvals",
      searchFields: Object.values(APPROVAL_FIELDS),
      group: "agent",
      order: 55,
      component: ApprovalsPane,
    });
  },
});
