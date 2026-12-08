import { Switch as BaseSwitch } from "@base-ui/react/switch";
import {
  createContext,
  use,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "./class-name";
import { usePressFeedback } from "./press-feedback";
import { switchVariants, type SwitchVariants } from "./switch.stylex";

interface SwitchState {
  slots: ReturnType<typeof switchVariants>;
  control: BaseSwitch.Root.Props;
}

const SwitchContext = createContext<SwitchState | null>(null);

function useSwitch(): SwitchState {
  const state = use(SwitchContext);
  if (!state) throw new Error("Switch parts must render inside Switch");
  return state;
}

export interface SwitchProps
  extends
    Omit<BaseSwitch.Root.Props, "className" | "render" | "children" | "style">,
    SwitchVariants {
  children: ReactNode;
  className?: string;
  style?: React.CSSProperties;
}

// HeroUI styles its state on the field root; Base UI keeps it on the control, so the root
// mirrors the state it hands to `Switch.Content`.
function SwitchRoot({
  children,
  className,
  style,
  size,
  checked,
  defaultChecked = false,
  onCheckedChange,
  ...control
}: SwitchProps) {
  const [uncontrolled, setUncontrolled] = useState(defaultChecked);
  const isSelected = checked ?? uncontrolled;
  const slots = switchVariants({ size });
  const press = usePressFeedback(control);
  return (
    <SwitchContext
      value={{
        slots,
        control: {
          ...control,
          ...press.events,
          checked: isSelected,
          onCheckedChange(next, details) {
            if (checked === undefined) setUncontrolled(next);
            onCheckedChange?.(next, details);
          },
        },
      }}
    >
      <div
        data-slot="switch"
        data-selected={isSelected ? "" : undefined}
        data-disabled={control.disabled ? "" : undefined}
        style={style}
        className={clsx(slots.base(control.disabled, press.pressed), className)}
      >
        {children}
      </div>
    </SwitchContext>
  );
}

function SwitchContent({
  className,
  ...props
}: Omit<
  ComponentPropsWithRef<typeof BaseSwitch.Root>,
  keyof BaseSwitch.Root.Props
> & {
  className?: string;
  children?: ReactNode;
}) {
  const { slots, control } = useSwitch();
  return (
    <BaseSwitch.Root
      data-slot="switch-content"
      {...props}
      {...control}
      className={composeClassName(slots.content(), className)}
    />
  );
}

function part(slot: "control" | "thumb" | "icon") {
  function Part({ className, ...props }: ComponentPropsWithRef<"span">) {
    const { slots, control } = useSwitch();
    return (
      <span
        data-slot={`switch-${slot}`}
        {...props}
        className={clsx(
          slots[slot](Boolean(control.checked), control.disabled),
          className,
        )}
      />
    );
  }
  return Part;
}

export const Switch = Object.assign(SwitchRoot, {
  Root: SwitchRoot,
  Content: SwitchContent,
  Control: part("control"),
  Thumb: part("thumb"),
  Icon: part("icon"),
});
