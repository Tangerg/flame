import { createContext, use, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { chipVariants, type ChipVariants } from "./chip.styles";

const ChipContext = createContext(chipVariants());

export interface ChipProps
  extends Omit<ComponentPropsWithRef<"span">, "color">, ChipVariants {}

function ChipRoot({
  children,
  className,
  color,
  size,
  variant,
  ...props
}: ChipProps) {
  const slots = chipVariants({ color, size, variant });
  return (
    <ChipContext value={slots}>
      <span
        data-slot="chip"
        {...props}
        className={clsx(slots.base(), className)}
      >
        {typeof children === "string" || typeof children === "number" ? (
          <ChipLabel>{children}</ChipLabel>
        ) : (
          children
        )}
      </span>
    </ChipContext>
  );
}

function ChipLabel({ className, ...props }: ComponentPropsWithRef<"span">) {
  const slots = use(ChipContext);
  return (
    <span
      data-slot="chip-label"
      {...props}
      className={clsx(slots.label(), className)}
    />
  );
}

export const Chip = Object.assign(ChipRoot, {
  Root: ChipRoot,
  Label: ChipLabel,
});
