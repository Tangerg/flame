import type {VariantProps} from "tailwind-variants/lite";

import {tv} from "tailwind-variants/lite";

export const scrollShadowVariants = tv({
  defaultVariants: {
    hideScrollBar: false,
    orientation: "vertical",
    variant: "fade",
  },
  slots: {
    base: "scroll-shadow",
  },
  variants: {
    hideScrollBar: {
      false: {},
      true: {
        base: "scroll-shadow--hide-scrollbar",
      },
    },
    orientation: {
      horizontal: {
        base: "scroll-shadow--horizontal",
      },
      vertical: {
        base: "scroll-shadow--vertical",
      },
    },
    variant: {
      fade: {
        base: "scroll-shadow--fade",
      },
    },
  },
});

export type ScrollShadowVariants = VariantProps<typeof scrollShadowVariants>;
