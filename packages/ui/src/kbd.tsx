import { createContext, use, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { kbdVariants, type KbdVariants } from "./kbd.styles";

const KbdContext = createContext(kbdVariants());

export interface KbdProps extends ComponentPropsWithRef<"kbd">, KbdVariants {}

function KbdRoot({ className, variant, ...props }: KbdProps) {
  const slots = kbdVariants({ variant });
  return (
    <KbdContext value={slots}>
      <kbd
        data-slot="kbd"
        {...props}
        className={clsx(slots.base(), className)}
      />
    </KbdContext>
  );
}

function KbdAbbr({ className, ...props }: ComponentPropsWithRef<"abbr">) {
  const slots = use(KbdContext);
  return <abbr {...props} className={clsx(slots.abbr(), className)} />;
}

function KbdContent({ className, ...props }: ComponentPropsWithRef<"span">) {
  const slots = use(KbdContext);
  return <span {...props} className={clsx(slots.content(), className)} />;
}

export const Kbd = Object.assign(KbdRoot, {
  Root: KbdRoot,
  Abbr: KbdAbbr,
  Content: KbdContent,
});
