import { Checkbox as BaseCheckbox } from "@base-ui/react/checkbox";
import {
  createContext,
  use,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "./class-name";
import { checkboxVariants, type CheckboxVariants } from "./checkbox.stylex";

interface CheckboxState {
  slots: ReturnType<typeof checkboxVariants>;
  control: BaseCheckbox.Root.Props;
  isSelected: boolean;
  invalid: boolean;
}

const CheckboxContext = createContext<CheckboxState | null>(null);

function useCheckbox(): CheckboxState {
  const state = use(CheckboxContext);
  if (!state) throw new Error("Checkbox parts must render inside Checkbox");
  return state;
}

export interface CheckboxProps
  extends
    Omit<
      BaseCheckbox.Root.Props,
      "className" | "render" | "children" | "style"
    >,
    CheckboxVariants {
  children: ReactNode;
  className?: string;
  style?: React.CSSProperties;
}

// HeroUI styles its state on the field root; Base UI keeps it on the control, so the root
// mirrors the selection it hands to `Checkbox.Content`.
function CheckboxRoot({
  children,
  className,
  style,
  variant,
  checked,
  defaultChecked = false,
  onCheckedChange,
  ...control
}: CheckboxProps) {
  const [uncontrolled, setUncontrolled] = useState(defaultChecked);
  const isSelected = checked ?? uncontrolled;
  const slots = checkboxVariants({ variant });
  return (
    <CheckboxContext
      value={{
        slots,
        isSelected,
        invalid:
          control["aria-invalid"] === true ||
          control["aria-invalid"] === "true",
        control: {
          ...control,
          checked: isSelected,
          onCheckedChange(next, details) {
            if (checked === undefined) setUncontrolled(next);
            onCheckedChange?.(next, details);
          },
        },
      }}
    >
      <div
        data-slot="checkbox"
        data-selected={isSelected && !control.indeterminate ? "" : undefined}
        data-indeterminate={control.indeterminate ? "" : undefined}
        data-disabled={control.disabled ? "" : undefined}
        style={style}
        className={clsx(slots.base(control.disabled), className)}
      >
        {children}
      </div>
    </CheckboxContext>
  );
}

function CheckboxContent({
  className,
  ...props
}: Omit<
  ComponentPropsWithRef<typeof BaseCheckbox.Root>,
  keyof BaseCheckbox.Root.Props
> & {
  className?: string;
  children?: ReactNode;
}) {
  const { slots, control } = useCheckbox();
  return (
    <BaseCheckbox.Root
      data-slot="checkbox-content"
      {...props}
      {...control}
      className={composeClassName(slots.content(), className)}
    />
  );
}

function CheckboxControl({
  className,
  ...props
}: ComponentPropsWithRef<"span">) {
  const { slots, isSelected, control, invalid } = useCheckbox();
  return (
    <span
      data-slot="checkbox-control"
      {...props}
      className={clsx(
        slots.control(isSelected, control.indeterminate, invalid),
        className,
      )}
    />
  );
}

function CheckboxIndicator({
  children,
  className,
  ...props
}: Omit<ComponentPropsWithRef<"span">, "children"> & {
  children?: ReactNode | ((state: { isSelected: boolean }) => ReactNode);
}) {
  const { slots, isSelected, control, invalid } = useCheckbox();
  const showCheckmark = isSelected && !control.indeterminate;
  return (
    <span
      aria-hidden="true"
      data-slot="checkbox-indicator"
      {...props}
      className={clsx(slots.indicator(), className)}
    >
      {typeof children === "function" ? (
        children({ isSelected })
      ) : children ? (
        children
      ) : (
        <>
          <svg
            aria-hidden="true"
            data-slot="checkbox-default-indicator--checkmark"
            className={slots.checkmark(showCheckmark, invalid)}
            fill="none"
            role="presentation"
            stroke="currentColor"
            strokeDasharray={22}
            strokeDashoffset={showCheckmark ? 44 : 66}
            strokeLinecap="round"
            strokeLinejoin="round"
            strokeWidth={2}
            viewBox="0 0 17 18"
          >
            <polyline points="1 9 7 14 15 4" />
          </svg>
          <svg
            aria-hidden="true"
            data-slot="checkbox-default-indicator--indeterminate"
            className={slots.indeterminateMark(control.indeterminate, invalid)}
            fill="none"
            role="presentation"
            stroke="currentColor"
            strokeLinecap="round"
            strokeWidth={3}
            viewBox="0 0 24 24"
          >
            <line x1="21" x2="3" y1="12" y2="12" />
          </svg>
        </>
      )}
    </span>
  );
}

export const Checkbox = Object.assign(CheckboxRoot, {
  Root: CheckboxRoot,
  Content: CheckboxContent,
  Control: CheckboxControl,
  Indicator: CheckboxIndicator,
});
