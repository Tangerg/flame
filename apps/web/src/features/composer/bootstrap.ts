import { definePlugin } from "@/extensions/definePlugin";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { AGENT_SESSIONS } from "@/features/agent/public/services";
import { RUNTIME_STREAM } from "@/features/connection/public/services";
import { type ComposerOwner } from "@/features/composer/adapters/composerStatePorts";
import { SelectionActionMenu } from "@/features/composer/ui/SelectionActionMenu";
export function createComposerBootstrap(composer: ComposerOwner) {
  return definePlugin({
    name: "flame.builtin.composer-bootstrap",
    requires: { sessions: AGENT_SESSIONS, stream: RUNTIME_STREAM },
    setup(ctx) {
      ctx.lifetime.defer(composer.start());
      contributeLayout(ctx.contributions, "app.overlay", {
        id: "selection-actions",
        order: 60,
        component: SelectionActionMenu,
      });
    },
  });
}
