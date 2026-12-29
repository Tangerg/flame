import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useActiveMessageHistory } from "@/features/agent/public/conversation";
import { useMessageContext } from "@/features/chat/public/messageContext";
import { canEditMessage } from "@/features/chat/message-actions/application/messageActionAvailability";
import { Pencil } from "@flame/icons/react";
import { MessageActions } from "@flame/ui";
function EditButton() {
  const t = useT();
  const { message, edit, editButton } = useMessageContext();
  const history = useActiveMessageHistory();
  if (!canEditMessage(message, history)) return null;

  return (
    <MessageActions.Button
      ref={editButton}
      icon={Pencil}
      label={t("msgActions.edit")}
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
