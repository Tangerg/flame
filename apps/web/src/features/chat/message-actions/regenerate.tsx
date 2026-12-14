import { useNotifications } from "@/features/notifications/public/notifier";
import { useAgent } from "@/features/agent/public/agent";
import { useComposer } from "@/features/composer/public/composer";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useMessageContext } from "@/features/chat/public/messageContext";
import { canRegenerateMessage } from "@/features/chat/message-actions/application/messageActionAvailability";
import { regenerateMessage } from "@/features/chat/message-actions/public/messageActions";
import { MessageActionButton } from "@/features/chat/message-actions/MessageActionButton";
import { useActiveConversationMessages } from "@/features/agent/public/conversation";
function RegenerateButton() {
  const { messages: notifications } = useNotifications();
  const agentAccess = useAgent();
  const composerAccess = useComposer();

  const t = useT();
  const { message: msg, runActive } = useMessageContext();
  const messages = useActiveConversationMessages();
  if (runActive || !canRegenerateMessage(msg, messages)) return null;

  return (
    <MessageActionButton
      icon="rerun"
      aria-label={t("msgActions.regenerate")}
      role={msg.role}
      onClick={() => regenerateMessage(notifications, agentAccess, composerAccess, msg)}
    />
  );
}

export const messageRegenerate = definePlugin({
  name: "flame.builtin.message-regenerate",
  setup(ctx) {
    contributeLayout(ctx.contributions, "message.actions", {
      id: "regenerate",
      order: 10,
      component: RegenerateButton,
    });
  },
});
