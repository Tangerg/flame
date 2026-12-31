import { Check } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useEffect, useId, useState } from "react";
import { Announcement } from "../basic/announcement";
import { useChoiceFocus, type ChoiceOrigin } from "./choice-focus";
import { Dropdown } from "../basic/dropdown";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { Spinner } from "../basic/spinner";
import { color, leading, motion, space, type, weight } from "../tokens.stylex";
import { ToolButton } from "../basic/tool-button";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  stack: { display: "grid", placeItems: "center", flexShrink: 0 },
  glyph: {
    display: "flex",
    gridArea: "1 / 1",
    transitionProperty: "opacity, scale",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  hidden: { opacity: 0, scale: 0.75 },
  row: {
    alignItems: "flex-start",
    gap: space.s2,
    paddingBlock: space.s2,
  },
  icon: { color: color.muted },
  text: {
    minWidth: 0,
    maxWidth: "42ch",
    whiteSpace: "normal",
    overflowWrap: "anywhere",
  },
  name: {
    display: "block",
    fontWeight: weight.medium,
    color: color.foreground,
  },
  description: {
    display: "block",
    lineHeight: leading.snug,
    color: color.muted,
  },
});

export interface ModeOption<Value extends string> {
  value: Value;
  label: string;
  icon: IconGlyph;
  description: string;
}

export interface ModeMenuProps<Value extends string> {
  label: string;
  options: readonly ModeOption<Value>[];
  value: NoInfer<Value>;
  trigger: {
    label: string;
    actionLabel: string;
    icon: IconGlyph;
    hint?: string;
    warning?: boolean;
    className?: string;
  };
  origin?: ChoiceOrigin;
  disabled?: boolean;
  onApply(value: NoInfer<Value>): Promise<string | undefined>;
}

export function ModeMenu<Value extends string>({
  label,
  options,
  value,
  trigger,
  origin,
  disabled,
  onApply,
}: ModeMenuProps<Value>) {
  const id = useId();
  const {
    trigger: opener,
    popupRef,
    onOpenChange,
    captureResume,
    finalFocus,
  } = useChoiceFocus(origin);
  const [pending, setPending] = useState(false);
  const [receipt, setReceipt] = useState<string>();
  useEffect(() => {
    if (!receipt) return;
    const timer = window.setTimeout(() => setReceipt(undefined), 1400);
    return () => window.clearTimeout(timer);
  }, [receipt]);

  async function apply(next: Value) {
    if (pending || disabled) return;
    const resume = captureResume();
    setReceipt(undefined);
    setPending(true);
    const message = await onApply(next).finally(() => setPending(false));
    if (message) {
      setReceipt(message);
      resume();
    }
  }

  return (
    <>
      <Dropdown onOpenChange={onOpenChange}>
        <ToolButton
          {...opener}
          label={trigger.label}
          actionLabel={trigger.actionLabel}
          hint={receipt || trigger.hint}
          aria-busy={pending}
          disabled={disabled}
          tone={trigger.warning ? "warning" : undefined}
          className={trigger.className}
          leading={
            <span {...stylex.props(styles.stack)}>
              <span
                {...stylex.props(
                  styles.glyph,
                  (pending || !!receipt) && styles.hidden,
                )}
              >
                <Icon glyph={trigger.icon} size={16} />
              </span>
              <span {...stylex.props(styles.glyph, !receipt && styles.hidden)}>
                <Icon glyph={Check} size={16} />
              </span>
              {pending && (
                <span {...stylex.props(styles.glyph)}>
                  <Spinner />
                </span>
              )}
            </span>
          }
        />
        <Dropdown.Popover
          placement="top start"
          ref={popupRef}
          finalFocus={finalFocus}
          aria-label={label}
        >
          <Dropdown.Menu>
            <Dropdown.Section
              selectionMode="single"
              selectedKeys={[value]}
              onSelectionChange={([next]) => {
                const selected = options.find(
                  (option) => option.value === next,
                );
                if (selected) void apply(selected.value);
              }}
            >
              <Dropdown.Header>{label}</Dropdown.Header>
              {options.map((option, index) => {
                const detail = `${id}-${index}`;
                return (
                  <Dropdown.Item
                    key={option.value}
                    id={option.value}
                    textValue={option.label}
                    aria-label={option.label}
                    aria-describedby={detail}
                    disabled={pending}
                    {...stylex.props(styles.row)}
                  >
                    <span
                      {...stylex.props(vocab.firstLine, styles.icon, type.uiMd)}
                    >
                      <Icon glyph={option.icon} />
                    </span>
                    <span {...stylex.props(styles.text)}>
                      <span {...stylex.props(styles.name, type.uiMd)}>
                        {option.label}
                      </span>
                      <span
                        id={detail}
                        {...stylex.props(styles.description, type.uiSm)}
                      >
                        {option.description}
                      </span>
                    </span>
                  </Dropdown.Item>
                );
              })}
            </Dropdown.Section>
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
      <Announcement>{receipt}</Announcement>
    </>
  );
}
