import type { StyleXStyles } from "@stylexjs/stylex";
import type { Tone } from "./tone";
import { vocab } from "./vocabulary";

export const toneInk = {
  default: vocab.muted,
  accent: vocab.accent,
  success: vocab.success,
  warning: vocab.warning,
  danger: vocab.danger,
} as const satisfies Record<Tone, StyleXStyles>;
