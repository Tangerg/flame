import { lazy } from "react";
import { definePlugin } from "@/extensions/definePlugin";
import { registerSettingsPane } from "@/features/settings/public/registerSettingsPane";
import { APPROVALS_PANE } from "@/features/settings/public/paneIDs";
import { APPROVAL_FIELDS } from "@/features/settings/public/fieldFocus";
const ApprovalsPane = lazy(() =>
  import(/* @flame-lazy:settings */ "@/features/approvals/ui/ApprovalsPane").then(
    ({ ApprovalsPane }) => ({
      default: ApprovalsPane,
    }),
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
