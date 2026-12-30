import { Toggle as BaseToggle } from "@base-ui/react/toggle";
import { ToggleGroup as BaseToggleGroup } from "@base-ui/react/toggle-group";
import * as stylex from "@stylexjs/stylex";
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

const GroupContext = createContext<{ size: Size } | null>(null);

export interface ToggleButtonProps extends ComponentPropsWithRef<
  typeof BaseToggle
> {
  isIconOnly?: boolean;
  size?: Size;
  variant?: "outline" | "ghost";
}

export function ToggleButton({
  className,
  isIconOnly,
  size,
  variant = "outline",
  ...props
}: ToggleButtonProps) {
  const group = use(GroupContext);
  const press = usePressFeedback(props);
  return (
    <BaseToggle
      data-slot="toggle-button"
      {...props}
      {...press.events}
      className={composeClassName(
        ({ disabled, pressed: selected }) =>
          buttonClassName(
            { isIconOnly, size: size ?? group?.size, variant },
            {
              disabled,
              selected,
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
  BaseToggleGroup.Props<Value>,
  "orientation"
> {
  size?: Size;
  /** Keeps one button selected, as a segmented choice does. */
  disallowEmptySelection?: boolean;
}

/** Several toggles that belong together. The arrow keys move between them. */
export function ToggleButtonGroup<Value extends string>({
  className,
  size,
  disallowEmptySelection,
  onValueChange,
  ...props
}: ToggleButtonGroupProps<Value>) {
  return (
    <GroupContext value={{ size }}>
      <BaseToggleGroup
        data-slot="toggle-button-group"
        {...props}
        onValueChange={(value, details) => {
          if (disallowEmptySelection && value.length === 0) {
            details.cancel();
            return;
          }
          onValueChange?.(value, details);
        }}
        className={composeClassName(
          stylex.props(styles.group).className,
          className,
        )}
      />
    </GroupContext>
  );
}
