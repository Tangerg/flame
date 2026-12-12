import { useLayoutEffect, useMemo, useRef } from "react";
import { matchesKeyboardEvent, normalizeHotkey } from "@tanstack/hotkeys";
import { isImeKey, useContentVisible } from "@flame/ui";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { SHORTCUT } from "@/features/command/public/commands";
import { useEffectiveCommands } from "@/features/command/public/shortcutOverrides";
import { clientCommandId } from "@/features/plugins/adapters/clientCommands";
import { useInstalledPlugins } from "@/features/plugins/context";
import { useTranscriptReader } from "@/ui/agent/transcript-reader";

const FIND = "Mod+F";

export function PendingTranscriptFind() {
  const visible = useContentVisible();
  const sessionId = useTranscriptReader()?.sessionId;
  return visible && sessionId ? <FindOnRegistration key={sessionId} /> : null;
}

function FindOnRegistration() {
  const settlement = useInstalledPlugins().useSettlement();
  const commands = useEffectiveCommands();
  const fixed = useExtensionPoint(SHORTCUT);
  const origin = useRef<Element | null>(null);
  const candidates = useMemo(() => {
    const ids = new Set<string>();
    for (const installation of settlement?.installations ?? []) {
      if (installation.presentation !== "admitted") continue;
      for (const entry of installation.selected.components) {
        if (entry.placement === "transcriptSearch")
          ids.add(clientCommandId(installation.id, entry.id, "find"));
      }
    }
    return ids;
  }, [settlement]);
  const combo = normalizeHotkey(FIND);
  const owner = commands.find((command) => command.combo === combo);
  const waiting =
    !owner &&
    !fixed.some((shortcut) => normalizeHotkey(shortcut.key) === combo) &&
    (!settlement || (candidates.size > 0 && !commands.some((command) => candidates.has(command.id))));

  useLayoutEffect(() => {
    // A cold reader can paint before either the catalog or its lazy search component.
    // Keep only the Find intent. Never replay a key against an unrelated late command.
    if (!waiting) {
      const target = origin.current;
      origin.current = null;
      if (target && document.activeElement === target && owner && candidates.has(owner.id))
        void owner.run();
      return;
    }

    const cancel = () => {
      origin.current = null;
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.repeat) return;
      if (event.defaultPrevented || isImeKey(event) || !matchesKeyboardEvent(event, FIND)) return;
      event.preventDefault();
      origin.current = document.activeElement;
    };
    const onNextKey = (event: KeyboardEvent) => {
      if (!origin.current || event.repeat) return;
      // Escape belongs to the pending Find before it can reach the composer's Stop command.
      if (event.key === "Escape" && !isImeKey(event)) event.preventDefault();
      cancel();
    };
    const controller = new AbortController();
    const { signal } = controller;
    window.addEventListener("keydown", onNextKey, { capture: true, signal });
    window.addEventListener("keydown", onKeyDown, { signal });
    window.addEventListener("pointerdown", cancel, { capture: true, signal });
    window.addEventListener("compositionstart", cancel, { capture: true, signal });
    window.addEventListener("focusout", cancel, { signal });
    window.addEventListener("blur", cancel, { signal });
    return () => controller.abort();
  }, [waiting, owner, candidates]);
  return null;
}
