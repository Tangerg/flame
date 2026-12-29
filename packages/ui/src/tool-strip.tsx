import { Toolbar as BaseToolbar } from "@base-ui/react/toolbar";
import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useLayoutEffect,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { buttonClassName, buttonVariants } from "./button.styles";
import { ConfirmDialog, type ConfirmDialogProps } from "./confirm-dialog";
import { DialogPresence } from "./dialog-presence";
import { Icon, type IconGlyph } from "./font-scale";
import { usePressFeedback } from "./press-feedback";
import { useSharedRef } from "./shared-ref";
import { toggleButtonVariants } from "./toggle-button.styles";
import { space } from "./tokens.stylex";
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

interface PendingToggle {
  label: string;
  confirm: NonNullable<ToolStripToggleProps["confirm"]>;
  trigger: RefObject<HTMLButtonElement | null>;
  enable(): void;
}

const RequestToggle = createContext<Dispatch<
  SetStateAction<PendingToggle | null>
> | null>(null);

function Strip({ label, children }: ToolStripProps) {
  const [request, ask] = useState<PendingToggle | null>(null);
  return (
    <RequestToggle value={ask}>
      <Tooltip.Provider>
        <BaseToolbar.Root
          aria-label={label}
          data-slot="tool-strip"
          {...stylex.props(styles.root)}
        >
          {children}
        </BaseToolbar.Root>
      </Tooltip.Provider>
      <DialogPresence>
        {request && (
          <ConfirmDialog
            open
            title={request.label}
            {...request.confirm}
            finalFocus={request.trigger}
            onCancel={() => ask(null)}
            onConfirm={() => {
              ask(null);
              request.enable();
            }}
          />
        )}
      </DialogPresence>
    </RequestToggle>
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

export interface ToolStripToggleProps {
  ref?: Ref<HTMLButtonElement>;
  label: string;
  icon?: IconGlyph;
  pressed: boolean;
  disabled?: boolean;
  onPressedChange(pressed: boolean): void;
  pressedLabel?: string;
  confirm?: Pick<
    ConfirmDialogProps,
    "description" | "confirmLabel" | "cancelLabel"
  >;
}

function Toggle({
  ref,
  label,
  icon,
  pressed,
  pressedLabel,
  disabled,
  onPressedChange,
  confirm,
}: ToolStripToggleProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  const ask = use(RequestToggle);
  if (!ask) throw new Error("ToolStrip.Toggle needs a ToolStrip");
  const canAsk = !!confirm && !pressed && !disabled;
  useLayoutEffect(() => {
    if (canAsk) {
      return () =>
        ask((current) => (current?.trigger === trigger ? null : current));
    }
  }, [canAsk, ask]);
  const text = pressed && pressedLabel ? pressedLabel : label;
  return (
    <Action
      ref={useSharedRef(trigger, ref)}
      disabled={disabled}
      label={icon ? label : text}
      icon={icon}
      hint={text}
      aria-pressed={pressed}
      aria-haspopup={confirm && !pressed ? "dialog" : undefined}
      onClick={() => {
        if (canAsk && confirm) {
          ask({ label, confirm, trigger, enable: () => onPressedChange(true) });
        } else {
          onPressedChange(!pressed);
        }
      }}
    />
  );
}

export const ToolStrip = Object.assign(Strip, { Action, Toggle, Link });
