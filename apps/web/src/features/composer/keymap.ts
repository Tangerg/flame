import type { AgentAccess } from "@/features/agent/public/agent";
import type { ComposerAccess } from "@/features/composer/public/composer";
import { definePlugin } from "@/extensions/definePlugin";
import { COMPOSER_KEY_BINDING } from "@/features/composer/public/extensionPoints";
import { composerKeyBindings } from "@/features/composer/application/composerKeyBindings";
import {
  recallNextComposerHistory,
  recallPreviousComposerHistory,
} from "@/features/composer/public/history";

export const composerKeymap = (agentAccess: AgentAccess, composerAccess: ComposerAccess) =>
  definePlugin({
    name: "flame.builtin.composer-keymap",
    setup(ctx) {
      for (const binding of composerKeyBindings({
        send: ({ submit }) => {
          if (composerAccess.hasInput() || !agentAccess.shownRequest.press("confirm")) submit();
          return true;
        },
        declineApproval: () => agentAccess.shownRequest.press("deny"),
        stopRun: () =>
          agentAccess.shownRequest.press("escape") ||
          composerAccess.takeBackSend() ||
          agentAccess.stopCurrentRootRun(),
        historyPrevious: () => recallPreviousComposerHistory(composerAccess),
        historyNext: () => recallNextComposerHistory(composerAccess),
      })) {
        ctx.contributions.add(COMPOSER_KEY_BINDING, binding);
      }
    },
  });
