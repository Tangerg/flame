import { Check } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { useEffect, useId, useState } from "react";
import { Announcement } from "../basic/announcement";
import { useChoiceFocus, type ChoiceOrigin } from "./choice-focus";
import { Dropdown } from "../basic/dropdown";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { Spinner } from "../basic/spinner";
import {
  color,
  leading,
  motion,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { ToolButton } from "../basic/tool-button";

const styles = stylex.create({
  warning: {
    "--tool-button-fg": color.warningSoftForeground,
    "--button-bg-hover": surface.warningSoft,
    "--button-bg-pressed": surface.warningSoft,
  },
  stack: { display: "grid", placeItems: "center", flexShrink: 0 },
  glyph: {
    display: "flex",
    gridArea: "1 / 1",
    transitionProperty: "opacity, scale",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  hidden: { opacity: 0, scale: 0.75 },
  heading: {
    paddingInline: space.s2,
    paddingTop: space.s1,
    paddingBottom: space.s0_5,
    fontWeight: weight.medium,
    color: color.foregroundFaint,
    overflowWrap: "anywhere",
  },
  row: {
    alignItems: "flex-start",
    gap: space.s2,
    paddingBlock: space.s2,
    paddingInlineStart: space.s2,
    paddingInlineEnd: space.s8,
  },
  icon: {
    display: "grid",
    height: "1lh",
    placeItems: "center",
    color: color.muted,
    flexShrink: 0,
  },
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
  check: {
    top: `calc(${space.s2} + 0.5lh)`,
    color: color.accentSoftForeground,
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
  const popup = useChoiceFocus(origin);
  const [pending, setPending] = useState(false);
  const [receipt, setReceipt] = useState<string>();
  useEffect(() => {
    if (!receipt) return;
    const timer = window.setTimeout(() => setReceipt(undefined), 1400);
    return () => window.clearTimeout(timer);
  }, [receipt]);

  async function apply(next: Value) {
    if (pending || disabled) return;
    const resume = popup.captureResume();
    setReceipt(undefined);
    setPending(true);
    try {
      const message = await onApply(next);
      if (message) {
        setReceipt(message);
        resume();
      }
    } finally {
      setPending(false);
    }
  }

  return (
    <>
      <Dropdown onOpenChange={popup.onOpenChange}>
        <ToolButton
          {...popup.trigger}
          label={trigger.label}
          actionLabel={trigger.actionLabel}
          hint={receipt || trigger.hint}
          aria-busy={pending}
          disabled={disabled}
          className={clsx(
            trigger.className,
            stylex.props(trigger.warning && styles.warning).className,
          )}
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
                  <Spinner color="current" size="sm" />
                </span>
              )}
            </span>
          }
        />
        <Dropdown.Popover
          placement="top start"
          ref={popup.popupRef}
          finalFocus={popup.finalFocus}
          aria-labelledby={id}
        >
          <Dropdown.Menu>
            <div id={id} {...stylex.props(styles.heading, type.uiSm)}>
              {label}
            </div>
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
                    <span {...stylex.props(styles.icon, type.uiMd)}>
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
                    <Dropdown.ItemIndicator
                      placement="end"
                      {...stylex.props(styles.check, type.uiMd)}
                    />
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
