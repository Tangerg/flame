import { Toolbar as BaseToolbar } from "@base-ui/react/toolbar";
import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode, type Ref } from "react";
import { buttonClassName, buttonVariants } from "./button.styles";
import { Icon, type IconGlyph } from "./font-scale";
import { usePressFeedback } from "./press-feedback";
import { toggleButtonVariants } from "./toggle-button.styles";
import { space } from "../tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
  root: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    minWidth: 0,
    gap: space.s1,
  },
});

export interface ToolStripProps {
  label: string;
  children: ReactNode;
}

function Strip({ label, children }: ToolStripProps) {
  return (
    <Tooltip.Provider>
      <BaseToolbar.Root
        aria-label={label}
        data-slot="tool-strip"
        {...stylex.props(styles.root)}
      >
        {children}
      </BaseToolbar.Root>
    </Tooltip.Provider>
  );
}

export interface ToolStripActionProps extends Pick<
  BaseToolbar.Button.Props,
  "onClick" | "disabled" | "style" | "aria-expanded" | "aria-haspopup"
> {
  ref?: Ref<HTMLButtonElement>;
  label: string;
  icon?: IconGlyph;
  hint?: string;
  "aria-pressed"?: boolean;
}

const small = { variant: "ghost", size: "sm" } as const;

function Action({
  label,
  icon,
  hint,
  "aria-pressed": pressed,
  ...props
}: ToolStripActionProps) {
  const [focused, setFocused] = useState(false);
  const hold = usePressFeedback<HTMLButtonElement>({
    onBlur: () => setFocused(false),
  });
  const variant = { ...small, isIconOnly: !!icon };
  const button = (
    <BaseToolbar.Button
      {...props}
      {...hold.events}
      aria-label={icon ? label : undefined}
      aria-pressed={pressed}
      data-selected={pressed ? "" : undefined}
      onFocus={() => setFocused(true)}
      focusableWhenDisabled={focused}
      className={({ disabled }) =>
        pressed === undefined
          ? buttonClassName(variant, {
              disabled,
              pressed: !disabled && hold.pressed,
            })
          : toggleButtonVariants(
              variant,
              { pressed, disabled },
              null,
              hold.pressed,
            )
      }
    >
      {icon ? <Icon glyph={icon} /> : label}
    </BaseToolbar.Button>
  );
  if (!icon) return button;
  return (
    <Tooltip disableHoverablePopup>
      {button}
      <Tooltip.Content>{hint ?? label}</Tooltip.Content>
    </Tooltip>
  );
}

export interface ToolStripLinkProps {
  label: string;
  icon: IconGlyph;
  href: string;
}

function Link({ label, icon, href }: ToolStripLinkProps) {
  return (
    <Tooltip disableHoverablePopup>
      <BaseToolbar.Link
        aria-label={label}
        href={href}
        target="_blank"
        rel="noreferrer noopener"
        className={buttonVariants({ ...small, isIconOnly: true })}
      >
        <Icon glyph={icon} />
      </BaseToolbar.Link>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}

export interface ToolStripToggleProps extends Pick<
  ToolStripActionProps,
  "ref" | "label" | "icon" | "disabled" | "aria-haspopup"
> {
  pressed: boolean;
  onPressedChange(pressed: boolean): void;
  pressedLabel?: string;
}

function Toggle({
  label,
  icon,
  pressed,
  pressedLabel,
  onPressedChange,
  ...props
}: ToolStripToggleProps) {
  const text = pressed && pressedLabel ? pressedLabel : label;
  return (
    <Action
      {...props}
      label={icon ? label : text}
      icon={icon}
      hint={text}
      aria-pressed={pressed}
      onClick={() => onPressedChange(!pressed)}
    />
  );
}

export const ToolStrip = Object.assign(Strip, { Action, Toggle, Link });
