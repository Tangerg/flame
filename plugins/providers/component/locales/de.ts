export const de: Record<string, string> = {
  "providers.unavailable": "Anbieter nicht verfügbar",
  "providers.connection.remove": "Gespeicherte Verbindung entfernen",
  "providers.connection.remove.title": "Gespeicherte Verbindung entfernen?",
  "providers.connection.remove.body":
    "Flame entfernt die gespeicherte Basis-URL und den API-Schlüssel für {{provider}}.",
  "providers.connection.removed": "Gespeicherte Verbindung entfernt.",
  "providers.apiKey.replace": "API-Schlüssel ersetzen…",
  "providers.apiKey.clear": "Gespeicherten Schlüssel entfernen",
  "providers.apiKey.clear.title": "Gespeicherten Schlüssel entfernen?",
  "providers.apiKey.clear.body":
    "{{provider}} verliert seinen gespeicherten API-Schlüssel. Zum erneuten Verbinden musst du ihn wieder einfügen.",
  "providers.apiKey.aria": "{{provider}} API-Schlüssel",
  "providers.baseUrl.mount":
    "Gib den Gateway-Pfad an. Das SDK hängt {{suffix}} an.",
  "providers.baseUrl.apiBase":
    "Gib die vollständige API-Basis einschließlich des Versionspfads des Gateways an.",
  "providers.baseUrl.appends":
    "Das SDK hängt {{suffix}} an. Der API-Pfad lautet {{path}}.",
  "providers.baseUrl.suffix": "Der Endpunktpfad muss auf {{suffix}} enden.",
  "providers.baseUrl.invalid":
    "Verwende eine HTTP(S)-URL ohne Zugangsdaten, Abfrage oder Fragment.",
  "providers.baseUrl.aria": "{{provider}} Basis-URL",
  "providers.key": "API-Schlüssel konfiguriert",
  "providers.testOutcome.unknown":
    "Das Ergebnis des Verbindungstests ist unbekannt.",
  "providers.save": "Speichern",
  "providers.saving": "Wird gespeichert…",
  "providers.test": "Testen",
  "providers.testing": "Test läuft…",
  "providers.connectionOk": "Verbindung OK",
  "providers.models.error": "Modelle konnten nicht geladen werden.",
  "providers.filter": "Anbieter suchen…",
  "providers.filter.clear": "Anbietersuche leeren",
  "providers.filter.empty": "Keine Anbieter passen zu „{{query}}“.",
  "providers.configured": "Konfigurierte Anbieter",
  "providers.available": "Verfügbare Anbieter",
  "providers.empty": "Keine Anbieter",
  "providers.empty.sub": "Die Runtime meldet keine unterstützten LLM-Anbieter.",
  "providers.managed": "Verwaltet",
  "providers.unlink": "Schlüsselverknüpfung entfernen",
  "providers.unlink.title": "Verknüpfung zum verwalteten Schlüssel entfernen?",
  "providers.unlink.body":
    "Der Verweis für {{provider}} wird entfernt. Der verwaltete Schlüssel bleibt erhalten.",
  "providers.fromEnv": "Aus Umgebung",
  "providers.utility.title": "Hilfsmodell",
  "providers.utility.desc":
    "Modell für Zusammenfassungen, Titel und Faktenextraktion.",
  "providers.utility.main": "Runtime-Standard verwenden",
  "providers.embedding.title": "Embedding-Modell",
  "providers.embedding.desc": "Verbessert das Ranking im Agent-Memory.",
  "providers.embedding.off": "Aus",
  "providers.embedding.none":
    "Füge einen Anbieter mit Embedding-Unterstützung hinzu, etwa OpenAI.",
  "providers.testOutcome.notConfigured":
    "Schließe zuerst die Anbieterkonfiguration ab.",
  "providers.testOutcome.failed":
    "Der Anbieter war nicht erreichbar oder hat die Testanfrage abgelehnt.",
  "providers.apiKey.label": "API-Schlüssel",
  "providers.baseUrl.label": "Basis-URL",
  "providers.baseUrl.labelRequired": "Basis-URL · erforderlich",
  "providers.baseUrl.required":
    "Dieser Anbieter braucht eine Basis-URL, bevor er gespeichert werden kann.",
  "providers.saveAndTest": "Speichern & testen",
  "providers.saved": "Gespeichert",
  "providers.role.loadError":
    "Diese Einstellung konnte nicht geladen werden, ihr aktueller Wert ist unbekannt.",
  "providers.role.stale":
    "Zeigt den zuletzt bekannten Wert – die Aktualisierung ist fehlgeschlagen.",
  "providers.notConfigured": "Nicht konfiguriert",
  "providers.role.unlisted": "Das aktuelle Modell steht nicht im Katalog.",
  "providers.setup.done":
    "Ein Anbieter ist bereit. Schließe die Einstellungen, um zurückzukehren – dein Entwurf ist noch da.",
  "providers.roles.heading": "Modellrollen",
  "rpcError.invalid_credentials":
    "Der Anbieter hat den API-Key abgelehnt — prüfe ihn in den Anbieter-Einstellungen.",
  "rpcError.timeout":
    "Die Anfrage an den Modellanbieter hat das Zeitlimit überschritten — Verbindung prüfen und erneut versuchen.",
  title: "Modellanbieter",
  cancel: "Abbrechen",
  reading: "Wird geladen…",
  refresh: "Aktualisieren",
  retry: "Erneut versuchen",
  "command.uncertain":
    "Das Ergebnis des ursprünglichen Befehls ist nicht bestätigt. Gleiche es ab, bevor du einen weiteren Befehl ausführst oder den Katalog wechselst.",
  "command.reconcile": "Ursprünglichen Befehl abgleichen",
  "command.confirmed": "Ursprüngliches Ergebnis bestätigt",
  "read.retained": "Die letzte akzeptierte Lesung bleibt erhalten.",
  close: "Schließen",
  "providers.embedding.noPreset":
    "Für die konfigurierten Anbieter ist kein voreingestelltes Embedding-Modell verfügbar.",
};
