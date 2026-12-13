import { useCopy } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useCurrentMessage } from "@/features/chat/public/messageContext";
import { messageCopyText } from "@/features/chat/message-actions/presentation/copyPayloads";
import { MessageActionButton } from "@/features/chat/message-actions/MessageActionButton";
function CopyButton() {
  const t = useT();
  const msg = useCurrentMessage();
  const text = messageCopyText(msg);
  const copy = useCopy(text, t("msgActions.copy"));
  if (!text) return null;

  return (
    <MessageActionButton
      data-message-copy=""
      icon="copy"
      role={msg.role}
      aria-label={t("msgActions.copy")}
      onClick={() => void copy()}
    />
  );
}

export const messageCopy = definePlugin({
  name: "flame.builtin.message-copy",
  setup(ctx) {
    contributeLayout(ctx.contributions, "message.actions", {
      id: "copy",
      order: 0,
      component: CopyButton,
    });
  },
});
