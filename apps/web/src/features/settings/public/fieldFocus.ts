import { createContext, use, useLayoutEffect, useRef } from "react";
import { isConcealed, useContentVisible } from "@flame/ui";
import { type MessageKey, useT } from "@/lib/i18n/index";

export const FONT_SMOOTHING_FIELD = "settings.font.smoothing";
export const REQUIRE_ISOLATION_FIELD = "packages.requireIsolation";

export const SettingsFieldFocus = createContext<{
  key: MessageKey;
  acknowledge: () => void;
} | null>(null);

export function useSettingsField(key: MessageKey) {
  const t = useT();
  const attention = use(SettingsFieldFocus);
  const visible = useContentVisible();
  const ref = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const control = ref.current;
    if (!visible || attention?.key !== key || !control || isConcealed(control)) return;
    attention.acknowledge();
    control.focus();
  }, [attention, key, visible]);

  return { label: t(key), ref };
}
