import { useLayoutEffect, useMemo, useState } from "react";
import { normalizeHotkey } from "@tanstack/hotkeys";
import { FindBar, isFindKey, useContentVisible, useFindBar } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useOptionalComposer } from "@/features/composer/public/composer";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { SHORTCUT } from "@/features/command/public/commands";
import { useEffectiveCommands } from "@/features/command/public/shortcutOverrides";
import { clientCommandId } from "@/features/plugins/adapters/clientCommands";
import { isPresented } from "@/features/plugins/application/packages";
import { useInstalledPlugins } from "@/features/plugins/application/installedPluginsContext";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useSessionContent } from "@/features/agent/public/sessionMaterial";

const FIND = "Mod+F";

export function PendingTranscriptFind() {
  const visible = useContentVisible();
  const sessionId = useActiveSessionId();
  return visible && sessionId ? <FindOnRegistration key={sessionId} sessionId={sessionId} /> : null;
}

function FindOnRegistration({ sessionId }: { sessionId: string }) {
  const empty = useSessionContent(sessionId) === "empty";
  const settlement = useInstalledPlugins().useSettlement();
  const commands = useEffectiveCommands();
  const fixed = useExtensionPoint(SHORTCUT);
  const composer = useOptionalComposer();
  const t = useT();
  const finder = useFindBar({ captureFocusReturn: composer?.captureEditorFocusReturn });
  const { open, show, dismiss } = finder;
  const [query, setQuery] = useState("");
  const [composing, setComposing] = useState(false);
  const candidates = useMemo(() => {
    const ids = new Set<string>();
    for (const installation of settlement?.installations ?? []) {
      if (!isPresented(installation)) continue;
      for (const entry of installation.release.components) {
        if (entry.placement === "transcriptSearch") {
          ids.add(clientCommandId(installation.id, entry.id, "find"));
        }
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
    if (!waiting || open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.repeat || !isFindKey(event)) return;
      event.preventDefault();
      setQuery("");
      show();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [waiting, open, show]);

  useLayoutEffect(() => {
    if (waiting || composing || !open) return;
    if (empty || !owner || !candidates.has(owner.id)) {
      finder.close();
      return;
    }
    const input = finder.captureInput();
    dismiss();
    if (input) void owner.run(input);
  }, [waiting, composing, open, owner, candidates, empty, finder, dismiss]);

  if (!open) return null;
  return (
    <div
      onBlur={(event) => {
        if (event.currentTarget.contains(event.relatedTarget)) return;
        dismiss();
        setComposing(false);
      }}
      onCompositionStart={() => setComposing(true)}
      onCompositionEnd={() => setComposing(false)}
      onKeyDown={(event) => {
        if (!isFindKey(event.nativeEvent)) return;
        event.preventDefault();
        event.stopPropagation();
        show();
      }}
    >
      <FindBar
        {...finder.bar}
        labels={{
          find: t("find.label"),
          previous: t("find.previous"),
          next: t("find.next"),
          close: t("common.close"),
        }}
        query={query}
        onQueryChange={setQuery}
        pending={t("common.loading")}
      />
    </div>
  );
}
