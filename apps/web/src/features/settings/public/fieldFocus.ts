import { createContext, use, useLayoutEffect, useRef } from "react";
import { isConcealed, useContentVisible } from "@flame/ui";
import { type MessageKey, useT } from "@/lib/i18n/index";

export const APPEARANCE_FIELDS = {
  theme: "settings.theme",
  accent: "settings.accent",
  contrast: "settings.contrast",
  paperTexture: "settings.paperTexture",
  textureStrength: "settings.paperTexture.strength",
  interfaceFont: "settings.font.ui",
  codeFont: "settings.font.code",
  interfaceSize: "settings.font.size",
  codeSize: "settings.font.codeSize",
  fontSmoothing: "settings.font.smoothing",
  layout: "settings.layout",
  density: "settings.density",
  corners: "settings.radius",
  motion: "settings.motion",
  language: "settings.language.label",
} as const;

export const BEHAVIOR_FIELDS = {
  activitySteps: "settings.activitySteps",
  streamReveal: "settings.streamReveal",
} as const;

export const REQUIRE_ISOLATION_FIELD = "packages.requireIsolation";
export const APPROVAL_FIELDS = {
  mode: "approvals.mode",
  rules: "approvals.rules",
} as const;

export const CONNECTION_FIELDS = {
  mode: "settings.connection.mode",
  url: "settings.connection.url",
  token: "settings.connection.token",
  remoteName: "settings.connection.remoteName",
  knownStore: "settings.connection.knownStore",
} as const;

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
