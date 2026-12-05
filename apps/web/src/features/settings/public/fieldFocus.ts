import { createContext, use, useLayoutEffect, useRef } from "react";
import { isConcealed, useContentVisible } from "@flame/ui";
import { type MessageKey, useT } from "@/lib/i18n/index";

export const FONT_SMOOTHING_FIELD = "settings.font.smoothing";
export const REQUIRE_ISOLATION_FIELD = "packages.requireIsolation";
export const CONTRAST_FIELD = "settings.contrast";
export const RUNTIME_URL_FIELD = "settings.connection.url";
export const RUNTIME_TOKEN_FIELD = "settings.connection.token";

export const SettingsFieldFocus = createContext<{
  key: MessageKey;
  acknowledge: () => void;
} | null>(null);

export function useSettingsField<T extends HTMLElement = HTMLElement>(key: MessageKey) {
  const t = useT();
  const attention = use(SettingsFieldFocus);
  const visible = useContentVisible();
  const ref = useRef<T>(null);
  useLayoutEffect(() => {
    const control = ref.current;
    if (!visible || attention?.key !== key || !control || isConcealed(control)) return;
    control.focus();
    if (control.ownerDocument.activeElement === control) attention.acknowledge();
  }, [attention, key, visible]);

  return { label: t(key), ref };
}
