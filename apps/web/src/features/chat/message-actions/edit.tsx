import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useActiveConversationMessages } from "@/features/agent/public/conversation";
import { useMessageContext } from "@/features/chat/public/messageContext";
import { canEditMessage } from "@/features/chat/message-actions/application/messageActionAvailability";
import { MessageActionButton } from "@/features/chat/message-actions/MessageActionButton";
function EditButton() {
  const t = useT();
  const { message, edit, editButton } = useMessageContext();
  const messages = useActiveConversationMessages();
  if (!canEditMessage(message, messages)) return null;

  return (
    <MessageActionButton
      ref={editButton}
      icon="edit"
      aria-label={t("msgActions.edit")}
      role={message.role}
      onClick={edit}
    />
  );
}

export const messageEdit = definePlugin({
  name: "flame.builtin.message-edit",
  setup(ctx) {
    contributeLayout(ctx.contributions, "message.actions", {
      id: "edit",
      order: 5,
      component: EditButton,
    });
  },
});
