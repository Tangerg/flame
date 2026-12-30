import { createContext, use, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { badgeVariants, type BadgeVariants } from "./badge.styles";

const BadgeContext = createContext(badgeVariants());

export interface BadgeProps
  extends Omit<ComponentPropsWithRef<"span">, "color">, BadgeVariants {}

function BadgeRoot({
  children,
  className,
  color,
  placement,
  size,
  variant,
  ...props
}: BadgeProps) {
  const slots = badgeVariants({ color, placement, size, variant });
  return (
    <BadgeContext value={slots}>
      <span
        data-slot="badge"
        {...props}
        className={clsx(slots.base(), className)}
      >
        {typeof children === "string" || typeof children === "number" ? (
          <BadgeLabel>{children}</BadgeLabel>
        ) : (
          children
        )}
      </span>
    </BadgeContext>
  );
}

function BadgeLabel({ className, ...props }: ComponentPropsWithRef<"span">) {
  const slots = use(BadgeContext);
  return (
    <span
      data-slot="badge-label"
      {...props}
      className={clsx(slots.label(), className)}
    />
  );
}

/** Positions a badge over the element it annotates. */
function BadgeAnchor({ className, ...props }: ComponentPropsWithRef<"span">) {
  return (
    <span
      data-slot="badge-anchor"
      {...props}
      className={clsx(badgeVariants().anchor(), className)}
    />
  );
}

export const Badge = Object.assign(BadgeRoot, {
  Root: BadgeRoot,
  Label: BadgeLabel,
  Anchor: BadgeAnchor,
});
