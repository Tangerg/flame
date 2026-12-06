import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useMessageContext } from "@/features/chat/public/messageContext";
import { canEditMessage } from "@/features/chat/message-actions/application/messageActionAvailability";
import { MessageActionButton } from "@/features/chat/message-actions/MessageActionButton";
function EditButton() {
  const t = useT();
  const { message: msg, runActive, editInComposer } = useMessageContext();
  if (runActive || !canEditMessage(msg)) return null;

  return (
    <MessageActionButton
      icon="edit"
      aria-label={t("msgActions.editInComposer")}
      role={msg.role}
      onClick={(event) => editInComposer(event.currentTarget)}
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
