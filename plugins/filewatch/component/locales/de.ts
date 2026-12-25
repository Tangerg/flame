export const de = {
  title: "Dateibeobachtung",
  "read.failed": "Die Dateibeobachtung konnte nicht gelesen werden",
  "empty.title": "Es werden keine Dateien beobachtet",
  "empty.sub":
    "Sobald sich eine angegebene Datei ändert, werden deine Anweisungen in dieser Sitzung ausgeführt.",
  "empty.noSession":
    "Öffne zuerst eine Sitzung mit einem Arbeitsbereich und richte die Beobachtung dann hier ein.",
  follow: "Dateien beobachten",
  stop: "Beenden",
  "state.applying": "Wird angewendet…",
  "state.watching": "Wird beobachtet",
  inactive:
    "Der Hintergrundprozess läuft nicht, Änderungen bleiben unbemerkt. Prüfe das Plugin in den Einstellungen.",
  failed: "Beobachtung unterbrochen",
  rearm: "Erneut beobachten",
  waiting: "Einige Änderungen warten und werden erneut versucht",
  paths: "Pfade",
  instructions: "Anweisungen",
  session: "Sitzung",
  folder: "Ordner",
  rule: "Regel",
  "session.current": "Diese Sitzung",
  "session.deleted": "Sitzung gelöscht",
  "session.new": "Eine neue Sitzung pro Änderung",
  "editor.title": "{{title}} bearbeiten",
  "editor.name": "Name",
  "editor.paths.hint":
    "Einer pro Zeile, relativ zu {{folder}}. Bei einem Ordner zählt nur sein direkter Inhalt.",
  "editor.paths.outside": "{{path}} liegt außerhalb von {{folder}}.",
  "editor.paths.many":
    "Es sind {{entered}} Pfade. Eine Regel erlaubt höchstens {{limit}}.",
  "editor.instructions.hint":
    "Sie werden nach jeder Änderung in dieser Sitzung ausgeführt.",
  "editor.start": "Beobachtung starten",
  "stop.title": "„{{title}}“ beenden?",
  "stop.description":
    "Die Regel wird gelöscht, spätere Änderungen werden ignoriert. Begonnene Arbeit läuft weiter, ihr Verlauf bleibt erhalten.",
  "conflict.edit":
    "Diese Regel wurde während deiner Bearbeitung geändert. Erneutes Speichern ersetzt diese Änderung.",
  "conflict.stop":
    "Diese Regel wurde seit dem Öffnen geändert. Bestätige erneut, um sie trotzdem zu beenden.",
  "conflict.rule":
    "Die Regel wurde inzwischen geändert. Angezeigt wird der neueste Stand.",
  "said.saved": "Gespeichert.",
  "said.stopped": "Beobachtung beendet.",
  "history.paths_one": "{{path}} und {{count}} weiterer",
  "history.paths_other": "{{path}} und {{count}} weitere",
  "history.resync": "Alle Pfade erneut geprüft",
  "history.resync.sub":
    "Welche Dateien sich geändert hatten, war nicht feststellbar.",
  "history.unread": "Der Stand dieser Arbeit konnte nicht gelesen werden",
  "history.earlier": "Frühere anzeigen",
  "run.pending": "Wartet auf Start",
  "run.running": "Läuft",
  "run.waiting": "Eingabe nötig",
  "run.failed": "Fehlgeschlagen",
  "run.timedOut": "Zeitüberschreitung",
  "run.canceled": "Abgebrochen",
  "run.lost": "Nicht wiederherstellbar",
  "run.deleted": "Gelöscht",
  "run.refused": "Nicht gestartet",
  "rpcError.target_workspace":
    "Die Sitzung verwendet jetzt einen anderen Ordner.",
  "rpcError.target_project":
    "Die Sitzung gehört jetzt zu einem anderen Projekt.",
} as const;
