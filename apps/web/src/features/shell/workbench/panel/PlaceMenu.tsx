import * as stylex from "@stylexjs/stylex";
import { useRef, type ComponentProps, type ReactElement, type ReactNode } from "react";
import { Dropdown, vocab } from "@flame/ui";
import { useComposer } from "@/features/composer/public/composer";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { type IconName } from "@/ui/icons/index";

const styles = stylex.create({
  menu: { width: "min(320px, calc(100vw - 32px))" },
});

export type MenuPlacement = ComponentProps<typeof Dropdown.Popover>["placement"];

export interface PlaceOption {
  id: string;
  name: string;
  label: ReactNode;
  title?: string;
}

/** Chooses one part of where a draft will work, then hands the focus to its composer. */
export function PlaceMenu({
  label,
  icon,
  placement,
  trigger,
  options,
  selected,
  onSelect,
  action,
}: {
  label: string;
  icon: IconName;
  placement: MenuPlacement;
  trigger: ReactElement;
  /** Undefined while the choices are still being read. */
  options: readonly PlaceOption[] | undefined;
  selected: string | undefined;
  onSelect(id: string): void;
  /** An answer that is not in the list. One that asks in turn waits until the list is gone. */
  action: { icon: IconName; label: string; asks?: boolean; disabled?: boolean; run(): void };
}) {
  const t = useT();
  const composer = useComposer();
  const settled = useRef(false);
  const asking = useRef(false);
  const settle = (run: () => void) => {
    settled.current = true;
    run();
  };
  return (
    <Dropdown
      onOpenChange={(open) => {
        if (open) settled.current = asking.current = false;
      }}
      onOpenChangeComplete={(open) => {
        if (!open && asking.current) action.run();
      }}
    >
      <Dropdown.Trigger render={trigger} />
      <Dropdown.Popover
        placement={placement}
        aria-label={label}
        className={stylex.props(styles.menu).className}
        finalFocus={() => {
          if (!settled.current) return true;
          composer.focus();
          return false;
        }}
      >
        <Dropdown.Menu>
          {options ? (
            <Dropdown.Section
              selectionMode="single"
              selectedKeys={selected ? [selected] : []}
              onSelectionChange={([id]) => {
                if (id) settle(() => onSelect(id));
              }}
            >
              {options.map(({ id, name, label, title }) => (
                <Dropdown.Item key={id} id={id} textValue={name} title={title}>
                  <Icon name={icon} size="sm" className={stylex.props(vocab.muted).className} />
                  {label}
                  <Dropdown.ItemIndicator
                    placement="end"
                    className={stylex.props(vocab.accent).className}
                  />
                </Dropdown.Item>
              ))}
            </Dropdown.Section>
          ) : (
            <Dropdown.Item disabled>
              <Icon name={icon} size="sm" className={stylex.props(vocab.faint).className} />
              <span>{t("common.loading")}</span>
            </Dropdown.Item>
          )}
          <Dropdown.Item
            disabled={action.disabled}
            onClick={() => {
              if (action.asks) asking.current = true;
              else settle(action.run);
            }}
          >
            <Icon name={action.icon} size="sm" className={stylex.props(vocab.muted).className} />
            <span>{action.label}</span>
          </Dropdown.Item>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
