import type {VariantProps} from "tailwind-variants/lite";

import {tv} from "tailwind-variants/lite";

export const fieldErrorVariants = tv({
  base: "field-error",
});

export type FieldErrorVariants = VariantProps<typeof fieldErrorVariants>;
