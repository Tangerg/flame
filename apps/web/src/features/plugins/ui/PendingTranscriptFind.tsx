import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { matchesKeyboardEvent, normalizeHotkey } from "@tanstack/hotkeys";
import { isConcealed, isImeKey, SearchField, Spinner, useContentVisible } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { useOptionalComposer } from "@/features/composer/public/composer";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { SHORTCUT } from "@/features/command/public/commands";
import { useEffectiveCommands } from "@/features/command/public/shortcutOverrides";
import { clientCommandId } from "@/features/plugins/adapters/clientCommands";
import { useInstalledPlugins } from "@/features/plugins/context";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useSessionEmpty } from "@/features/agent/public/sessionMaterial";

const FIND = "Mod+F";

export function PendingTranscriptFind() {
  const visible = useContentVisible();
  const sessionId = useActiveSessionId();
  return visible && sessionId ? <FindOnRegistration key={sessionId} sessionId={sessionId} /> : null;
}

function FindOnRegistration({ sessionId }: { sessionId: string }) {
  const empty = useSessionEmpty(sessionId);
  const settlement = useInstalledPlugins().useSettlement();
  const commands = useEffectiveCommands();
  const fixed = useExtensionPoint(SHORTCUT);
  const composer = useOptionalComposer();
  const t = useT();
  const input = useRef<HTMLInputElement>(null);
  const [opening, setOpening] = useState<{ restoreFocus(): boolean } | null>(null);
  const [composing, setComposing] = useState(false);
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
    !empty &&
    !owner &&
    !fixed.some((shortcut) => normalizeHotkey(shortcut.key) === combo) &&
    (!settlement ||
      (candidates.size > 0 && !commands.some((command) => candidates.has(command.id))));

  useLayoutEffect(() => {
    if (!waiting || opening) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (
        event.defaultPrevented ||
        event.repeat ||
        isImeKey(event) ||
        !matchesKeyboardEvent(event, FIND)
      )
        return;
      event.preventDefault();
      const origin = document.activeElement;
      const restore =
        origin instanceof HTMLElement ? composer?.captureEditorFocusReturn(origin) : null;
      setOpening({
        restoreFocus() {
          if (!(origin instanceof HTMLElement) || !origin.isConnected || isConcealed(origin))
            return false;
          if (restore) return restore();
          origin.focus({ preventScroll: true });
          return document.activeElement === origin;
        },
      });
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [waiting, opening, composer]);

  useLayoutEffect(() => {
    const field = input.current;
    if (waiting || composing || !opening || !field) return;
    setOpening(null);
    if (document.activeElement !== field) return;
    if (empty || !owner || !candidates.has(owner.id)) {
      opening.restoreFocus();
      return;
    }
    // Dispatch the completed input only to the admitted Find command, never a raw keystroke.
    void owner.run({
      value: field.value,
      selectionStart: field.selectionStart ?? field.value.length,
      selectionEnd: field.selectionEnd ?? field.value.length,
      selectionDirection: field.selectionDirection ?? "none",
      restoreFocus: opening.restoreFocus,
    });
  }, [waiting, composing, opening, owner, candidates, empty]);

  if (!opening) return null;
  const loading = t("common.loading");
  return (
    <SearchField variant="secondary" style={{ paddingBlock: space.s1_5 }}>
      <SearchField.Group>
        <SearchField.SearchIcon />
        <SearchField.Input
          ref={input}
          autoFocus
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          aria-label={t("tools.family.search")}
          placeholder={loading}
          onBlur={() => {
            setOpening(null);
            setComposing(false);
          }}
          onCompositionStart={() => setComposing(true)}
          onCompositionEnd={() => setComposing(false)}
          onKeyDown={(event) => {
            if (isImeKey(event.nativeEvent)) return;
            if (matchesKeyboardEvent(event.nativeEvent, FIND)) {
              event.preventDefault();
              event.stopPropagation();
              event.currentTarget.select();
            } else if (event.key === "Escape") {
              event.preventDefault();
              event.stopPropagation();
              setOpening(null);
              opening.restoreFocus();
            }
          }}
        />
        <Spinner size="sm" aria-label={loading} style={{ marginInlineEnd: space.s2 }} />
      </SearchField.Group>
    </SearchField>
  );
}
