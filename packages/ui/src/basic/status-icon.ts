import {
  Alert,
  CircleAlert,
  CircleCheck,
  CircleInfo,
} from "@flame/icons/react";
import type { AlertVariants } from "./alert.styles";
import type { IconGlyph } from "./font-scale";

export const STATUS_ICON = {
  default: CircleInfo,
  accent: CircleInfo,
  success: CircleCheck,
  warning: Alert,
  danger: CircleAlert,
} satisfies Record<NonNullable<AlertVariants["status"]>, IconGlyph>;
