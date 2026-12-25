export const de: Record<string, string> = {
  "event.PreToolUse": "Vor der Ausführung eines Tools",
  "event.PreToolUse.matched": "Vor der Ausführung von „{{tool}}“",
  "event.PostToolUse": "Nach der Ausführung eines Tools",
  "event.PostToolUse.matched": "Nach der Ausführung von „{{tool}}“",
  "event.UserPromptSubmit": "Beim Senden einer Nachricht",
  "event.SessionStart": "Beim Start einer Sitzung",
  "event.PreCompact": "Vor dem Komprimieren des Kontexts",
  "event.Stop": "Am Ende eines Laufs",
  "event.Notification": "Wenn ein Lauf auf dich wartet",
  inject: "Kommt in den Kontext",
  required: "Blockiert bei einem Fehler",
  "scope.global": "Alle Ordner",
  "scope.repository": "Dieses Repository",
  trust: "Hooks dieses Repositorys vertrauen",
  "trust.sub":
    "Sie führen Befehle auf deinem Rechner aus, lies sie also zuerst. Das Vertrauen endet, sobald sich eine der Dateien ändert.",
  "trust.changed":
    "Die Hooks haben sich gerade geändert. Lies sie noch einmal und entscheide dann.",
  empty: "Noch keine Hooks",
  "empty.sub":
    "Ein Hook führt zu einem festen Zeitpunkt deinen eigenen Befehl aus oder fügt dem Kontext Text hinzu. Schreib Hooks für alle Ordner in ~/.flame/hooks.json oder für ein Repository in dessen .flame/hooks.json, zum Beispiel:",
  example: "Beispiel einer Hooks-Datei",
  "read.failed": "Die Hooks konnten nicht gelesen werden.",
};
