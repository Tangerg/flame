import { Toggle as BaseToggle } from "@base-ui/react/toggle";
import { ToggleGroup as BaseToggleGroup } from "@base-ui/react/toggle-group";
import { createContext, use, useMemo, type ComponentPropsWithRef } from "react";
import { composeClassName } from "../class-name";
import { usePressFeedback } from "./press-feedback";
import {
  toggleButtonGroupVariants,
  type ToggleButtonGroupVariants,
} from "./toggle-button-group.styles";
import {
  toggleButtonVariants,
  type ToggleButtonVariants,
} from "./toggle-button.styles";

const GroupContext = createContext<Pick<
  ToggleButtonVariants,
  "size" | "fullWidth"
> | null>(null);

export interface ToggleButtonProps
  extends ComponentPropsWithRef<typeof BaseToggle>, ToggleButtonVariants {}

export function ToggleButton({
  className,
  fullWidth,
  isIconOnly,
  size,
  variant,
  ...props
}: ToggleButtonProps) {
  const group = use(GroupContext);
  const press = usePressFeedback(props);
  return (
    <BaseToggle
      data-slot="toggle-button"
      {...props}
      {...press.events}
      // Base UI's persistent pressed state is HeroUI's selection, independent of a held press.
      render={(buttonProps, state) => (
        <button
          {...buttonProps}
          data-pressed={undefined}
          data-selected={state.pressed ? "" : undefined}
        />
      )}
      className={composeClassName(
        (state) =>
          toggleButtonVariants(
            {
              fullWidth,
              isIconOnly,
              size: size ?? group?.size,
              variant,
            },
            state,
            group,
            press.pressed,
          ),
        className,
      )}
    />
  );
}

export interface ToggleButtonGroupProps<Value extends string>
  extends
    Omit<BaseToggleGroup.Props<Value>, "orientation">,
    ToggleButtonGroupVariants {
  size?: ToggleButtonVariants["size"];
  /** Keeps one button selected, as a segmented choice does. */
  disallowEmptySelection?: boolean;
}

/** Several toggles that belong together. The arrow keys move between them. */
export function ToggleButtonGroup<Value extends string>({
  className,
  fullWidth,
  orientation,
  size,
  disallowEmptySelection,
  onValueChange,
  ...props
}: ToggleButtonGroupProps<Value>) {
  const state = useMemo(() => ({ size, fullWidth }), [size, fullWidth]);
  return (
    <GroupContext value={state}>
      <BaseToggleGroup
        data-slot="toggle-button-group"
        orientation={orientation}
        {...props}
        onValueChange={(value, details) => {
          if (disallowEmptySelection && value.length === 0) {
            details.cancel();
            return;
          }
          onValueChange?.(value, details);
        }}
        className={composeClassName(
          toggleButtonGroupVariants({ fullWidth, orientation }),
          className,
        )}
      />
    </GroupContext>
  );
}
