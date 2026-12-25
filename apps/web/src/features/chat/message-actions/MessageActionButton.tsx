import { type Message } from "@/features/agent/public/sessionView";
import { iconGlyph, type IconName } from "@/ui/icons/index";
import { Tooltip, Icon } from "@flame/ui";
import { type MouseEventHandler, type Ref } from "react";
interface MessageActionButtonProps {
  ref?: Ref<HTMLButtonElement>;
  icon: IconName;
  role: Message["role"];
  onClick?: MouseEventHandler<HTMLButtonElement>;
  className?: string;
  "aria-label": string;
  "aria-pressed"?: boolean;
}

export function MessageActionButton({ role, icon, ...props }: MessageActionButtonProps) {
  return (
    <Tooltip.Button
      {...props}
      placement={role === "user" ? "top end" : "top"}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      <Icon glyph={iconGlyph(icon)} />
    </Tooltip.Button>
  );
}
