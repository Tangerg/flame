export const de: Record<string, string> = {
  "mcp.tools.nameConflict":
    "Verfügbar als {{name}}. Der Kurzname wird auch von {{sources}} verwendet.",
  "mcp.add": "Server hinzufügen",
  "mcp.save": "Speichern",
  "mcp.saving": "Wird gespeichert…",
  "mcp.delete": "Löschen",
  "mcp.delete.title": "Diesen Server löschen?",
  "mcp.delete.body":
    "„{{server}}“ und seine Tools werden entfernt. Du kannst ihn später wieder hinzufügen.",
  "mcp.test": "Verbindung testen",
  "mcp.testing": "Verbindung wird getestet…",
  "mcp.connectionOk": "Verbindung OK",
  "mcp.toolCount_one": "{{count}} Tool",
  "mcp.toolCount_other": "{{count}} Tools",
  "mcp.empty": "Keine MCP-Server",
  "mcp.filter": "Server nach Namen suchen",
  "mcp.filter.clear": "Serversuche leeren",
  "mcp.filter.empty": "Keine passenden Server gefunden",
  "mcp.group.user": "Hinzugefügte Server",
  "mcp.group.plugin": "Server aus Plugins",
  "mcp.enable.aria": "{{server}} aktivieren",
  "mcp.edit": "{{server}} bearbeiten",
  "mcp.transport.stdio": "stdio",
  "mcp.transport.http": "Streamable HTTP",
  "mcp.signIn": "Anmelden",
  "mcp.signingIn": "Anmeldung läuft…",
  "mcp.signIn.unconfirmed":
    "Nach dem Neustart ließ sich das Ergebnis der letzten Anmeldung nicht bestätigen.",
  "mcp.signIn.aria": "Bei {{server}} anmelden",
  "mcp.signingIn.aria": "Anmeldung läuft… {{server}}",
  "mcp.reconnect": "Neu verbinden",
  "mcp.reconnect.aria": "{{server}} neu verbinden",
  "mcp.status.ready": "Verbunden",
  "mcp.status.disabled": "Deaktiviert",
  "mcp.status.disconnected": "Nicht verbunden",
  "mcp.status.connecting": "Verbindung wird hergestellt…",
  "mcp.status.failed": "Verbindung fehlgeschlagen",
  "mcp.status.authorizationRequired": "Anmeldung erforderlich",
  "mcp.form.name.aria": "Servername",
  "mcp.form.transport.aria": "Transport",
  "mcp.form.args": "Argumente",
  "mcp.form.args.add": "Argument hinzufügen",
  "mcp.form.args.value": "Argument",
  "mcp.form.env": "Umgebungsvariablen",
  "mcp.form.env.add": "Variable hinzufügen",
  "mcp.form.env.invalid": "Verwende für jede Variable einen anderen Namen.",
  "mcp.form.env.clear": "Gespeicherte Umgebung entfernen",
  "mcp.form.env.targetChanged":
    "Das Prozessziel hat sich geändert. Eine neue Umgebung eingeben oder die gespeicherten Werte entfernen.",
  "mcp.form.url.aria": "Server-URL",
  "mcp.form.auth.placeholder": "Autorisierungstoken (optional)",
  "mcp.form.auth.keep": "Leer lassen, um das gespeicherte Token zu behalten",
  "mcp.form.auth.clear": "Gespeicherte Autorisierung entfernen",
  "mcp.form.auth.originChanged":
    "Der Ursprung des Endpunkts hat sich geändert. Neue Autorisierung eingeben oder den gespeicherten Wert entfernen.",
  "mcp.form.auth.aria": "Autorisierungstoken",
  "mcp.form.headers": "Anfrage-Header",
  "mcp.form.headers.add": "Header hinzufügen",
  "mcp.form.headers.invalid":
    "Verwende für jeden Anfrage-Header einen anderen Namen.",
  "mcp.form.headers.clear": "Gespeicherte Header entfernen",
  "mcp.form.headers.originChanged":
    "Der Ursprung des Endpunkts hat sich geändert. Neue Header eingeben oder die gespeicherten Werte entfernen.",
  "mcp.form.rows.name": "Name",
  "mcp.form.rows.value": "Wert",
  "mcp.form.rows.remove": "Zeile entfernen",
  "mcp.form.rows.replace": "Gespeicherte Werte ersetzen",
  "mcp.form.description.aria": "Beschreibung",
  "mcp.import": "Aus JSON importieren",
  "mcp.import.confirm": "Importieren",
  "mcp.importing": "Import läuft…",
  "mcp.import.ok_one": "{{count}} Server importiert",
  "mcp.import.ok_other": "{{count}} Server importiert",
  "mcp.import.partial_one": "{{count}} von {{total}} Servern importiert.",
  "mcp.import.partial_other": "{{count}} von {{total}} Servern importiert.",
  "mcp.import.invalidJson": "Gib gültiges JSON ein.",
  "mcp.import.invalidShape":
    "Verwende eine gültige MCP-Konfiguration mit einem „mcpServers“-Objekt.",
  "mcp.import.invalidName":
    "Der Servername „{{server}}“ entspricht nicht den Namensregeln der Runtime. Ändere den Schlüssel und versuche es erneut.",
  "mcp.import.missingTransport":
    "Gib für Server „{{server}}“ entweder einen Befehl oder eine URL an.",
  "mcp.import.missingCommand":
    "Füge für den Server „{{server}}“ einen Befehl hinzu.",
  "mcp.import.missingUrl": "Füge für den Server „{{server}}“ eine URL hinzu.",
  "mcp.import.empty": "Füge unter „mcpServers“ mindestens einen Server hinzu.",
  "mcp.tools.enabled": "Aktiviert",
  "mcp.tools.autoApprove": "Automatisch genehmigen",
  "mcp.tools.enableToView": "Aktiviere den Server, um seine Tools anzuzeigen.",
  "mcp.tools.empty": "Dieser Server stellt keine Tools bereit",
  "mcp.tools.enable.aria": "{{tool}} aktivieren",
  "mcp.tools.autoApprove.aria": "{{tool}} automatisch genehmigen",
  "mcp.error.loadTools": "Tools konnten nicht geladen werden",
  "mcp.error.loadAutoApproveRules":
    "Regeln für automatische Genehmigung konnten nicht geladen werden",
  "mcp.testOutcome.timedOut":
    "Zeitüberschreitung beim Verbindungstest. Prüfe den Server und das Handshake-Timeout.",
  "mcp.testOutcome.failed":
    "Der Server hat keine Verbindung hergestellt oder keine gültige Tool-Liste geliefert. Prüfe die Einstellungen und versuche es erneut.",
  "mcp.import.config": "JSON-Konfiguration",
  "mcpStatus.mcp_authorization_required":
    "Dieser Server verlangt eine Anmeldung, bevor er nutzbar ist.",
  "mcpStatus.mcp_authorization_failed":
    "Die Anmeldung wurde nicht abgeschlossen. Versuche es erneut.",
  "mcpStatus.mcp_tool_discovery_failed":
    "Verbunden, aber dieser Server hat keine verwendbare Tool-Liste geliefert. Prüfe den Server und versuche es erneut.",
  "mcpStatus.mcp_configuration_failed":
    "Die Konfiguration oder die gespeicherten Anmeldedaten dieses Servers konnten nicht verwendet werden. Prüfe die Einstellungen und versuche es erneut.",
  "mcpStatus.mcp_dial_failed":
    "Dieser Server ist nicht erreichbar — prüfe Befehl oder URL und versuche es erneut.",
  "common.cancel": "Abbrechen",
  "common.close": "Schließen",
  "command.uncertain":
    "Das Ergebnis des ursprünglichen Befehls ist nicht bestätigt. Gleiche es ab, bevor du einen weiteren Befehl ausführst oder den Katalog wechselst.",
  "command.reconcile": "Ursprünglichen Befehl abgleichen",
  "command.confirmed": "Ursprüngliches Ergebnis bestätigt",
  "read.retained": "Die letzte akzeptierte Lesung bleibt erhalten.",
  "mcp.import.unsupportedTransport":
    "Nicht unterstützter „type“ für Server „{{server}}“. Verwende „stdio“ oder „http“.",
  "mcp.import.headerConflict":
    "Server „{{server}}“ deklariert „{{header}}“ mehrfach. Behalte eine Deklaration.",
  title: "MCP-Server",
  retry: "Erneut versuchen",
  refresh: "Aktualisieren",
  reading: "Wird geladen…",
  "mcp.form.program": "Zugelassenes Programm",
  "mcp.form.program.none":
    "In der Runtime-Konfiguration ist kein Programm aktiviert.",
  "mcp.form.program.choose": "Programm wählen",
  "mcp.form.workspace": "Arbeitsbereich",
  "mcp.form.workspace.default": "Kein Arbeitsbereich",
  "mcp.form.args.replace": "Gespeicherte Argumente ersetzen",
  "mcp.form.args.required":
    "Gib die verborgenen Argumente erneut ein, um die Starteinstellungen zu ändern.",
  "mcp.form.clearFirst":
    "Entferne vor dem Transportwechsel die gespeicherten Zugangsdaten.",
  "mcp.form.timeout": "Handshake-Timeout (ms)",
  "mcp.form.timeout.invalid":
    "Gib eine ganze Zahl von 1 bis {{maximum}} ms ein.",
  "mcp.import.launch":
    "Wähle für {{server}} ein zugelassenes Programm und bei einer Verzeichnisangabe einen Arbeitsbereich.",
  "mcp.tools.unavailable": "Derzeit nicht verfügbar",
  "mcp.import.invalidTimeout":
    "{{server}} · Gib eine ganze Zahl von 1 bis {{maximum}} ms ein.",
};
