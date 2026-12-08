import type {VariantProps} from "tailwind-variants/lite";

import {tv} from "tailwind-variants/lite";

export const descriptionVariants = tv({
  base: "description",
});

export type DescriptionVariants = VariantProps<typeof descriptionVariants>;
