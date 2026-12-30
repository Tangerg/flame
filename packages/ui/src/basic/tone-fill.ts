import * as stylex from "@stylexjs/stylex";
import { color, surface } from "../tokens.stylex";

export const toneFill = stylex.create({
  default: { color: color.muted },
  accent: {
    backgroundColor: surface.accentSoft,
    color: color.accentSoftForeground,
  },
  success: {
    backgroundColor: surface.successSoft,
    color: color.successSoftForeground,
  },
  warning: {
    backgroundColor: surface.warningSoft,
    color: color.warningSoftForeground,
  },
  danger: {
    backgroundColor: surface.dangerSoft,
    color: color.dangerSoftForeground,
  },
});
