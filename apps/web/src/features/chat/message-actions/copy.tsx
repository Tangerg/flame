import { CopyButton } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useCurrentMessage } from "@/features/chat/public/messageContext";
import { messageCopyText } from "@/features/chat/message-actions/presentation/copyPayloads";

function MessageCopyButton() {
  const t = useT();
  const msg = useCurrentMessage();
  const text = messageCopyText(msg);
  if (!text) return null;

  return (
    <CopyButton
      data-message-copy=""
      material={text}
      label={t("msgActions.copy")}
      copiedLabel={t("common.copied")}
      placement={msg.role === "user" ? "top end" : "top"}
    />
  );
}

export const messageCopy = definePlugin({
  name: "flame.builtin.message-copy",
  setup(ctx) {
    contributeLayout(ctx.contributions, "message.actions", {
      id: "copy",
      order: 0,
      component: MessageCopyButton,
    });
  },
});
