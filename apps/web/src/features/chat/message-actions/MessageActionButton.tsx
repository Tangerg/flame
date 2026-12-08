import { type Message } from "@/features/agent/public/sessionView";
import { iconGlyph, type IconName } from "@/ui/icons/index";
import { Button, Tooltip, Icon } from "@flame/ui";
import { type MouseEventHandler } from "react";
interface MessageActionButtonProps {
  icon: IconName;
  role: Message["role"];
  onClick?: MouseEventHandler<HTMLButtonElement>;
  className?: string;
  "aria-label": string;
  "aria-pressed"?: boolean;
}

export function MessageActionButton({ role, icon, ...props }: MessageActionButtonProps) {
  return (
    <Tooltip>
      <Button {...props} variant="ghost" isIconOnly size="sm">
        <Icon glyph={iconGlyph(icon)} />
      </Button>
      <Tooltip.Content placement={role === "user" ? "top end" : "top"}>
        {props["aria-label"]}
      </Tooltip.Content>
    </Tooltip>
  );
}
