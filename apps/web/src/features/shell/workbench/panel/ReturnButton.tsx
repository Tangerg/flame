import { Button, Icon, Tooltip } from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";

export function ReturnButton({ label, onReturn }: { label: string; onReturn: () => void }) {
  return (
    <Tooltip>
      <Button
        aria-label={label}
        data-chrome-focus=""
        onClick={onReturn}
        variant="ghost"
        size="sm"
        isIconOnly
      >
        <Icon glyph={iconGlyph("arrow-left")} size="sm" />
      </Button>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}
