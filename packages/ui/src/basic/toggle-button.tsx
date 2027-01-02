import { Toggle as BaseToggle } from "@base-ui/react/toggle";
import { ToggleGroup as BaseToggleGroup } from "@base-ui/react/toggle-group";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { createContext, use, type ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
import { space } from "../tokens.stylex";
import { buttonClassName, type ButtonLook } from "./button.styles";
import { usePressFeedback } from "./press-feedback";

type Size = ButtonLook["size"];

const styles = stylex.create({
  group: {
    "@layer components": {
      display: "inline-flex",
      flexWrap: "wrap",
      alignItems: "center",
      gap: space.s1,
      maxWidth: "100%",
    },
  },
});

const GroupContext = createContext<{
  size: Size;
  /** One of them is always chosen. */
  isChoice: boolean;
} | null>(null);

export interface ToggleButtonProps
  extends
    Omit<ComponentPropsWithRef<"button">, "value">,
    Pick<ButtonLook, "isIconOnly" | "size" | "fullWidth"> {
  variant?: "outline" | "ghost";
  pressed?: boolean;
  onPressedChange?(pressed: boolean): void;
  /** Its value in a `ToggleButtonGroup`, which then holds its state. */
  value?: string;
}

export function ToggleButton({
  className,
  isIconOnly,
  size,
  fullWidth,
  variant = "outline",
  onPressedChange,
  ...props
}: ToggleButtonProps) {
  const group = use(GroupContext);
  const press = usePressFeedback(props);
  // Borderless, the choices of a row read like the tabs of a page.
  const isTab = !!group?.isChoice && variant === "ghost";
  return (
    <BaseToggle
      data-slot="toggle-button"
      {...props}
      {...press.events}
      onPressedChange={(pressed) => onPressedChange?.(pressed)}
      className={composeClassName(
        ({ disabled, pressed: selected }) =>
          buttonClassName(
            {
              isIconOnly,
              size: size ?? group?.size,
              fullWidth,
              variant,
              tone: isTab ? "muted" : undefined,
            },
            {
              mark: selected ? (isTab ? "current" : "on") : undefined,
              disabled,
              pressed: press.pressed,
              crowded: group !== null,
            },
          ),
        className,
      )}
    />
  );
}

export interface ToggleButtonGroupProps<Value extends string> extends Omit<
  ComponentPropsWithRef<"div">,
  "defaultValue"
> {
  value: readonly Value[];
  onValueChange?(value: Value[]): void;
  /** Lets several be pressed at once. */
  multiple?: boolean;
  disabled?: boolean;
  size?: Size;
  /** Keeps one button selected, as a segmented choice does. */
  disallowEmptySelection?: boolean;
}

/** Several toggles that belong together. The arrow keys move between them. */
export function ToggleButtonGroup<Value extends string>({
  className,
  size,
  disallowEmptySelection,
  multiple,
  onValueChange,
  ...props
}: ToggleButtonGroupProps<Value>) {
  return (
    <GroupContext
      value={{ size, isChoice: !!disallowEmptySelection && !multiple }}
    >
      <BaseToggleGroup
        data-slot="toggle-button-group"
        {...props}
        multiple={multiple}
        onValueChange={(value, details) => {
          if (disallowEmptySelection && value.length === 0) {
            details.cancel();
            return;
          }
          onValueChange?.(value);
        }}
        className={clsx(stylex.props(styles.group).className, className)}
      />
    </GroupContext>
  );
}
