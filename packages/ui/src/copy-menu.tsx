import { ChevronDown } from "@flame/icons/react";
import { Button } from "./button";
import { useCopy } from "./clipboard";
import { CopyButton } from "./copy-button";
import { Dropdown } from "./dropdown";
import { Icon, type IconGlyph } from "./font-scale";
import { MoreMenu } from "./more-menu";

interface CopyChoice {
  label: string;
  material: string | (() => string);
}

/** A group of copy actions, each named for the value it writes. */
export interface CopyMenuProps {
  label: string;
  copiedLabel: string;
  items: readonly CopyChoice[];
}

/** A copy action in a menu that can also contain other commands. */
export interface CopyMenuItemProps extends CopyChoice {
  icon?: IconGlyph;
}

function CopyMenuItem({ icon, label, material }: CopyMenuItemProps) {
  const copy = useCopy(material, label);
  return (
    <MoreMenu.Item icon={icon} label={label} onClick={() => void copy()} />
  );
}

function CopyMenuRoot({ label, copiedLabel, items }: CopyMenuProps) {
  const first = items[0];
  if (!first) return null;
  if (items.length === 1) {
    return (
      <CopyButton
        showLabel
        label={first.label}
        material={first.material}
        copiedLabel={copiedLabel}
      />
    );
  }
  return (
    <Dropdown>
      <Button variant="ghost" size="sm">
        {label}
        <Icon glyph={ChevronDown} size="xs" />
      </Button>
      <Dropdown.Popover placement="bottom start">
        <Dropdown.Menu aria-label={label}>
          {items.map((item) => (
            <CopyMenuItem key={item.label} {...item} />
          ))}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

/** Offers one direct copy button or a menu of available values. */
export const CopyMenu = Object.assign(CopyMenuRoot, { Item: CopyMenuItem });
