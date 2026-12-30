import * as stylex from "@stylexjs/stylex";
import { space } from "@flame/ui/tokens.stylex";

const outdent = `calc(-1 * ${space.s2})`;

/** What has a fill reaches out around its text, which stands on the edge of the question. */
export const requestStyles = stylex.create({
  block: { marginInline: outdent },
  field: {
    width: `calc(100% + 2 * ${space.s2})`,
    marginInline: outdent,
    paddingInline: space.s2,
  },
});
