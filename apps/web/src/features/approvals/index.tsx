import { deferred } from "@/ui/deferred";
import { definePlugin } from "@/extensions/definePlugin";
import { SETTINGS_PANE } from "@/features/settings/public/panes";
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
    ctx.contributions.add(SETTINGS_PANE, {
      id: APPROVALS_PANE,
      label: "settings.pane.approvals",
      searchFields: Object.values(APPROVAL_FIELDS),
      icon: "shield-check",
      group: "agent",
      order: 2,
      component: ApprovalsPane,
    });
  },
});
