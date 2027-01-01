export const de: Record<string, string> = {
  title: "Modellanbieter",
  "providers.search": "Anbieter oder Modellrollen suchen",
  "providers.search.none": "Keine passenden Anbieter oder Modellrollen",
  "providers.none": "Kein aktiviertes Plugin bietet Modellanbieter an",
  "providers.unread": "Anbieter konnten nicht geladen werden",
  "providers.ready":
    "Ein Anbieter ist bereit. Schließe die Einstellungen, um zurückzukehren – dein Entwurf ist noch da.",
  "providers.said.saved": "Gespeichert.",
  "providers.said.disconnected": "Verbindung entfernt.",
  "providers.refused.changed":
    "Das wurde inzwischen geändert. Prüfe die neueste Version und versuche es erneut.",
  "providers.group.configured": "Eingerichtet",
  "providers.group.available": "Verfügbar",
  "providers.group.plan": "Abos",
  "providers.group.unavailable": "Nicht verfügbar",
  "providers.group.unavailable.note":
    "Kein aktiviertes Plugin bietet sie mehr an.",
  "providers.incomplete": "Einrichtung unvollständig",
  "providers.connection.launch": "Aus der Konfiguration von Flame",
  "providers.connection.managed": "Verwalteter Schlüssel",
  "providers.enable.named": "{{provider}} verwenden",
  "providers.actions": "Weitere Aktionen für {{provider}}",
  "providers.connect": "Verbinden",
  "providers.connect.named": "{{provider}} verbinden",
  "providers.signIn": "Anmelden",
  "providers.signIn.named": "Bei {{provider}} anmelden",
  "providers.account": "Konto verwalten",
  "providers.edit.title": "{{provider}}-Verbindung bearbeiten",
  "providers.disconnect": "Verbindung entfernen",
  "providers.disconnect.named": "{{provider}}-Verbindung entfernen",
  "providers.disconnect.title": "{{provider}}-Verbindung entfernen?",
  "providers.disconnect.saved":
    "Alles Gespeicherte wird gelöscht, auch der API-Schlüssel. Zum erneuten Verbinden brauchst du ihn wieder.",
  "providers.disconnect.managed":
    "Flame verwendet den verwalteten Schlüssel hier nicht mehr. Der Schlüssel selbst bleibt erhalten.",
  "providers.disconnect.address": "Die gespeicherte Basis-URL wird gelöscht.",
  "providers.group.plan.note":
    "Für Unterhaltungen, an denen du teilnimmst, nicht für geplante Aufgaben, selbstständige Ziele oder das Hilfsmodell.",
  "providers.plan": "Nur für Unterhaltungen, an denen du teilnimmst.",
  "providers.test.unsupported":
    "Kein schreibgeschützter Verbindungstest verfügbar. Es wurde keine Anfrage gesendet.",
  "providers.test.notEntitled":
    "Kein Abozugriff. Prüfe das Abo und den Arbeitsbereich.",
  "providers.test.quotaExhausted":
    "Ein Abolimit wurde erreicht. Prüfe die nächste Zurücksetzung und die Einstellungen für Mehrkosten.",
  "providers.goBalance":
    "Deaktiviere „Use balance“ in der OpenCode Console, um Zusatzkosten bei Überschreitung zu vermeiden. Bei Go Teams ist die Option standardmäßig aktiv.",
  "providers.minimaxCredits":
    "Verwende einen M Plan-Aboschlüssel (sk-cp-). Sobald dein Kontingent aufgebraucht ist, kann MiniMax gekaufte Credits abbuchen.",
  "providers.mimoKeys":
    "Wähle den Cluster aus der MiMo-Konsole. Nur persönliche Schlüssel (tp-) lassen sich testen. Teamschlüssel (ttp-) kannst du ohne Test speichern und verwenden.",
  "providers.nano":
    "Verwende einen Schlüssel mit „Subscription only“. Bei aktiviertem Guthabenverbrauch sperrt Flame Anfragen.",
  "providers.poe":
    "Poe kann enthaltene und gekaufte Punkte verwenden. Der Test prüft das Gesamtguthaben.",
  "providers.ollama":
    "Die Cloud kann kostenpflichtiges Guthaben verwenden. Prüfe die Abrechnung bei Ollama.",
  "providers.test": "Verbindung testen",
  "providers.test.again": "Erneut testen",
  "providers.test.running": "Test läuft…",
  "providers.test.previous": "Test der vorherigen Verbindung",
  "providers.test.reachable": "Verbindung OK",
  "providers.test.invalidCredentials":
    "Der Anbieter hat den API-Schlüssel abgelehnt.",
  "providers.test.signedOut": "Die Anmeldung ist nicht mehr gültig.",
  "providers.test.notConfigured":
    "Der Anbieter ist nicht vollständig eingerichtet oder ausgeschaltet.",
  "providers.test.timedOut": "Der Anbieter hat nicht rechtzeitig geantwortet.",
  "providers.test.failed":
    "Der Anbieter war nicht erreichbar oder hat die Testanfrage abgelehnt.",
  "providers.test.unknown": "Das Testergebnis ist unbekannt.",
  "providers.models.unread": "Modelle konnten nicht geladen werden",
  "providers.form.apiKey": "API-Schlüssel",
  "providers.form.apiKey.saved":
    "Ein Schlüssel ist gespeichert. Lass das Feld leer, um ihn zu behalten.",
  "providers.form.apiKey.managed":
    "Ein verwalteter Schlüssel wird verwendet. Lass das Feld leer, um ihn zu behalten.",
  "providers.form.apiKey.launch":
    "Der Schlüssel kommt aus der Konfiguration von Flame. Ein hier eingegebener wird stattdessen verwendet.",
  "providers.form.apiKey.missing": "Gib einen API-Schlüssel ein.",
  "providers.form.apiKey.retargeted":
    "Die Basis-URL hat sich geändert. Gib den API-Schlüssel erneut ein.",
  "providers.form.apiKey.refused":
    "Dieser Schlüssel kann nicht verwendet werden. Prüfe den Schlüssel und die Basis-URL.",
  "providers.form.baseUrl": "Basis-URL",
  "providers.form.baseUrl.optional":
    "Nur für ein Gateway oder einen Proxy nötig.",
  "providers.form.baseUrl.version":
    "Gib die vollständige API-Adresse samt Versionspfad wie /v1 ein.",
  "providers.form.baseUrl.mount":
    "Lass {{suffix}} weg. Es wird bei jeder Anfrage ergänzt.",
  "providers.form.baseUrl.sends": "Anfragen gehen an {{address}}.",
  "providers.form.baseUrl.suffix": "Die Adresse muss auf {{suffix}} enden.",
  "providers.form.baseUrl.missing": "Gib die Basis-URL ein.",
  "providers.form.baseUrl.invalid":
    "Gib eine Adresse ein, die mit http:// oder https:// beginnt, ohne Benutzername, Abfrage oder Fragment.",
  "providers.roles": "Modellrollen",
  "providers.role.unread": "Nicht geladen",
  "providers.role.off":
    "Dieses Modell ist nicht nutzbar: Sein Anbieter ist nicht verbunden oder ausgeschaltet.",
  "providers.role.unlisted": "Der Anbieter führt dieses Modell nicht auf.",
  "providers.utility": "Hilfsmodell",
  "providers.utility.use": "Für Zusammenfassungen, Titel und Faktenextraktion.",
  "providers.utility.unset": "Runtime-Standard",
  "providers.embedding": "Embedding-Modell",
  "providers.embedding.use":
    "Hilft beim Hinzufügen und Durchsuchen von Projektquellen und findet passende Erinnerungen.",
  "providers.embedding.unset": "Aus",
  "providers.embedding.custom": "Eigener Name…",
  "providers.embedding.customTitle": "Eigener Name für das Embedding-Modell",
  "providers.embedding.provider": "Anbieter",
  "providers.embedding.choose": "Anbieter auswählen",
  "providers.embedding.name": "Modell-ID oder Bereitstellungsname",
  "providers.embedding.invalid":
    "Gib einen Namen mit höchstens {{limit}} Zeichen ohne Leerzeichen oder unsichtbare Zeichen ein.",
  "providers.embedding.byName": "Modellname erforderlich",
  "providers.embedding.unavailable":
    "Dieser Anbieter unterstützt keine Embeddings mehr.",
  "providers.embedding.none":
    "Verbinde oder aktiviere einen Anbieter mit Embedding-Modellen.",
};
