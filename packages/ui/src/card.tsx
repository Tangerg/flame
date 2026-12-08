import { createContext, use, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import {
  cardVariants,
  type CardVariants,
} from "./styles/components/card.styles";
import {
  surfaceVariants,
  type SurfaceVariants,
} from "./styles/components/surface.styles";
import { SurfaceContext } from "./surface-context";

const CardContext = createContext(cardVariants());

export interface CardProps extends ComponentPropsWithRef<"div">, CardVariants {}

function CardRoot({ className, variant, ...props }: CardProps) {
  const slots = cardVariants({ variant });
  const card = (
    <div
      data-slot="card"
      {...props}
      className={clsx(slots.base(), className)}
    />
  );
  return (
    <CardContext value={slots}>
      {variant === "transparent" ? (
        card
      ) : (
        <SurfaceContext value>{card}</SurfaceContext>
      )}
    </CardContext>
  );
}

function part<Tag extends "div" | "h3" | "p">(
  tag: Tag,
  slot: "header" | "title" | "description" | "content" | "footer",
) {
  function Part({ className, ...props }: ComponentPropsWithRef<Tag>) {
    const slots = use(CardContext);
    const Element = tag as "div";
    return (
      <Element
        data-slot={`card-${slot}`}
        {...(props as ComponentPropsWithRef<"div">)}
        className={clsx(slots[slot](), className)}
      />
    );
  }
  return Part;
}

export const Card = Object.assign(CardRoot, {
  Root: CardRoot,
  Header: part("div", "header"),
  Title: part("h3", "title"),
  Description: part("p", "description"),
  Content: part("div", "content"),
  Footer: part("div", "footer"),
});

export interface SurfaceProps
  extends ComponentPropsWithRef<"div">, SurfaceVariants {}

export function Surface({ className, variant, ...props }: SurfaceProps) {
  const surface = (
    <div
      data-slot="surface"
      {...props}
      className={clsx(surfaceVariants({ variant }), className)}
    />
  );
  return variant === "transparent" ? (
    surface
  ) : (
    <SurfaceContext value>{surface}</SurfaceContext>
  );
}
