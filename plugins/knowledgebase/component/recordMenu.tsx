import type { ComponentProps, ReactNode, RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import { Ellipsis, Link } from "@flame/icons/react";
import {
  Dropdown,
  Icon,
  Label,
  Tooltip,
  useCopy,
  type IconGlyph,
} from "@flame/ui";

/** The rest of what can be done with the opened record. */
export function RecordMenu({
  trigger,
  children,
  t,
}: {
  /** Takes the focus back from a dialog the menu has opened. */
  trigger?: RefObject<HTMLButtonElement | null>;
  children: ReactNode;
  t: Translate;
}) {
  return (
    <Dropdown>
      <Tooltip.Button
        ref={trigger}
        aria-label={t("more")}
        variant="ghost"
        size="sm"
        isIconOnly
      >
        <Icon glyph={Ellipsis} />
      </Tooltip.Button>
      <Dropdown.Popover placement="bottom end" offset={6}>
        <Dropdown.Menu aria-label={t("more")}>{children}</Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

export function MenuItem({
  icon,
  label,
  ...item
}: {
  icon: IconGlyph;
  label: string;
} & Omit<ComponentProps<typeof Dropdown.Item>, "children">) {
  return (
    <Dropdown.Item {...item}>
      <Icon glyph={icon} size="md" />
      <Label>{label}</Label>
    </Dropdown.Item>
  );
}

/** Copies what leads back to exactly what is shown. */
export function CopyLinkItem({ link, t }: { link: string; t: Translate }) {
  const copy = useCopy(link, t("link.copy"));
  return (
    <MenuItem icon={Link} label={t("link.copy")} onClick={() => void copy()} />
  );
}
