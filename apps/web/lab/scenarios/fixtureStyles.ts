import * as stylex from "@stylexjs/stylex";
import { color, leading, space, weight } from "@flame/ui/tokens.stylex";

export const fx = stylex.create({
  pane: { display: "flex", minHeight: 0, flex: 1, flexDirection: "column" },
  scroller: {
    display: "flex",
    minHeight: 0,
    flex: 1,
    flexDirection: "column",
    gap: space.s0_5,
    overflowY: "auto",
    paddingInline: space.s2,
    paddingTop: space.s2,
  },
  contents: { display: "contents" },
  listHead: {
    paddingInline: space.s2,
    paddingBottom: space.s1,
    fontWeight: weight.semibold,
    color: color.foreground,
  },
  listFoot: {
    paddingInline: space.s4,
    paddingBottom: space.s3,
    lineHeight: leading.body,
    color: color.foregroundFaint,
  },
  footGap: { minHeight: space.s4 },
  ink: { color: color.foreground },
});
