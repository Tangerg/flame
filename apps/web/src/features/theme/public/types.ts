import type { Scheme } from "@/lib/appearance";
import type { Label, MessageKey } from "@/lib/i18n/index";
export interface ColorThemeSpec {
  id: string;
  label: Label;
  scheme: Scheme;
  icon?: string;
  order?: number;
  tokens?: Record<string, string>;
}

export interface AccentSpec {
  id: string;
  label: MessageKey;
  color: string;
  order?: number;
}
