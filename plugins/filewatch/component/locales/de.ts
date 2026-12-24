export const de = {
  title: "Dateibeobachtung",
  reading: "Wird gelesen…",
  "read.failed": "Die Dateibeobachtung konnte nicht gelesen werden",
  "read.retained":
    "Aktualisierung fehlgeschlagen. Die Angaben sind möglicherweise veraltet.",
  retry: "Erneut versuchen",
  "command.uncertain":
    "Das Ergebnis des letzten Befehls ist unbekannt. Prüfe es, um fortzufahren.",
  "command.reconcile": "Ergebnis prüfen",
  cancel: "Abbrechen",
  "empty.title": "Es werden keine Dateien beobachtet",
  "empty.sub":
    "Sobald sich eine angegebene Datei ändert, werden deine Anweisungen in dieser Unterhaltung ausgeführt.",
  "empty.noSession":
    "Öffne zuerst eine Unterhaltung mit einem Arbeitsbereich und richte die Beobachtung dann hier ein.",
  follow: "Dateien beobachten",
  edit: "Bearbeiten",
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
  session: "Unterhaltung",
  folder: "Ordner",
  rule: "Regel",
  "session.current": "Diese Unterhaltung",
  "session.untitled": "Unbenannte Unterhaltung",
  "session.deleted": "Unterhaltung gelöscht",
  "session.new": "Eine neue Unterhaltung pro Änderung",
  "session.open": "Unterhaltung öffnen",
  "session.missing": "Diese Unterhaltung ist nicht mehr verfügbar.",
  "editor.title": "{{title}} bearbeiten",
  "editor.close": "Editor schließen",
  "editor.name": "Name",
  "editor.paths.hint":
    "Einer pro Zeile, relativ zu {{folder}}. Bei einem Ordner zählt nur sein direkter Inhalt.",
  "editor.paths.outside": "{{path}} liegt außerhalb von {{folder}}.",
  "editor.paths.many":
    "Es sind {{entered}} Pfade. Eine Regel erlaubt höchstens {{limit}}.",
  "editor.instructions.hint":
    "Sie werden nach jeder Änderung in dieser Unterhaltung ausgeführt.",
  "editor.save": "Speichern",
  "editor.start": "Beobachtung starten",
  "stop.title": "{{title}} beenden?",
  "stop.description":
    "Die Regel wird gelöscht, spätere Änderungen werden ignoriert. Begonnene Arbeit läuft weiter, ihr Verlauf bleibt erhalten.",
  "stop.close": "Bestätigung schließen",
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
} as const;
