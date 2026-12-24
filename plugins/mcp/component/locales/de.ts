export const de: Record<string, string> = {
  title: "MCP-Server",
  "mcp.search": "Server durchsuchen",
  "mcp.search.none": "Keine passenden Server",
  "mcp.empty": "Noch keine MCP-Server",
  "mcp.error.load": "Server konnten nicht geladen werden",
  "mcp.group.user": "Hinzugefügte Server",
  "mcp.group.installation": "Server aus Plugins",
  "mcp.add": "Server hinzufügen",
  "mcp.add.more": "Weitere Möglichkeiten zum Hinzufügen",
  "mcp.edit": "„{{server}}“ bearbeiten",
  "mcp.actions": "Weitere Aktionen für {{server}}",
  "mcp.enable.aria": "{{server}} aktivieren",
  "mcp.reconnect": "Neu verbinden",
  "mcp.said.added": "Server hinzugefügt.",
  "mcp.said.saved": "Server gespeichert.",
  "mcp.said.deleted": "Server gelöscht.",
  "mcp.toolCount_one": "{{count}} Tool",
  "mcp.toolCount_other": "{{count}} Tools",
  "mcp.status.connecting": "Verbindung wird hergestellt…",
  "mcp.status.disconnected": "Nicht verbunden",
  "mcp.signIn": "Anmelden",
  "mcp.signIn.continue": "Schließe die Anmeldung im Browser ab.",
  "mcp.signIn.open": "Anmeldeseite öffnen",
  "mcp.refused.changed":
    "Dieser Server wurde inzwischen geändert. Prüfe die neueste Version und versuche es erneut.",
  "mcp.tools.label": "Tools von {{server}}",
  "mcp.tools.name": "Tool",
  "mcp.tools.enabled": "Aktiviert",
  "mcp.tools.enable.aria": "{{tool}} aktivieren",
  "mcp.tools.autoApprove": "Automatisch genehmigen",
  "mcp.tools.autoApprove.aria": "{{tool}} automatisch genehmigen",
  "mcp.tools.unavailable": "Derzeit nicht verfügbar",
  "mcp.tools.nameConflict":
    "Verfügbar als {{name}}. Der Kurzname wird auch von {{sources}} verwendet.",
  "mcp.tools.empty": "Dieser Server bietet keine Tools an.",
  "mcp.tools.afterConnect":
    "Seine Tools erscheinen hier, sobald er verbunden ist.",
  "mcp.error.loadTools": "Tools konnten nicht geladen werden",
  "mcp.error.loadAutoApproveRules":
    "Regeln für automatische Genehmigung konnten nicht geladen werden",
  "mcp.form.name": "Name",
  "mcp.form.name.missing": "Gib einen Namen ein.",
  "mcp.form.name.invalid":
    "Verwende bis zu 32 Kleinbuchstaben, Ziffern, Punkte, Unter- oder Bindestriche und beginne mit einem Buchstaben oder einer Ziffer.",
  "mcp.form.transport": "Verbindung",
  "mcp.transport.http": "HTTP",
  "mcp.transport.stdio": "Lokales Programm",
  "mcp.form.url": "URL",
  "mcp.form.url.missing":
    "Gib eine Adresse ein, die mit http:// oder https:// beginnt.",
  "mcp.form.authorization": "Authorization-Header",
  "mcp.form.authorization.retargeted":
    "Die URL hat sich geändert. Gib den Wert erneut ein oder entferne ihn.",
  "mcp.form.headers": "Weitere Anfrage-Header",
  "mcp.form.headers.add": "Header hinzufügen",
  "mcp.form.headers.missing": "Gib jedem Header einen Namen.",
  "mcp.form.headers.invalid":
    "Jeder Header braucht einen eigenen Namen. Für Authorization gibt es ein eigenes Feld.",
  "mcp.form.headers.retargeted":
    "Die URL hat sich geändert. Gib diese Werte erneut ein oder entferne sie.",
  "mcp.form.secret.stored": "Gespeichert; leer bleibt es unverändert",
  "mcp.form.secret.removed": "Wird beim Speichern entfernt",
  "mcp.form.secret.keep": "Behalten",
  "mcp.form.secret.remove": "Entfernen",
  "mcp.form.rows.name": "Name",
  "mcp.form.rows.value": "Wert",
  "mcp.form.rows.remove": "Zeile entfernen",
  "mcp.form.launch": "Starteinstellungen",
  "mcp.form.launch.hidden":
    "Gespeicherte Argumente und Variablen werden nicht mehr angezeigt. Gib sie zum Ändern neu ein.",
  "mcp.form.launch.replaced":
    "Beim Speichern ersetzen deine Angaben unten sie.",
  "mcp.form.launch.change": "Ändern",
  "mcp.form.launch.keep": "Bisherige behalten",
  "mcp.form.executable": "Programm",
  "mcp.form.executable.choose": "Programm wählen",
  "mcp.form.executable.none":
    "In der Runtime-Konfiguration ist kein Programm aktiviert.",
  "mcp.form.executable.missing": "Wähle ein Programm.",
  "mcp.form.workspace": "Ordner",
  "mcp.form.workspace.default": "Keiner",
  "mcp.form.args": "Argumente",
  "mcp.form.args.add": "Argument hinzufügen",
  "mcp.form.args.value": "Argument",
  "mcp.form.environment": "Umgebungsvariablen",
  "mcp.form.environment.add": "Variable hinzufügen",
  "mcp.form.environment.missing": "Gib jeder Variable einen Namen.",
  "mcp.form.environment.invalid":
    "Verwende für jede Variable einen anderen Namen.",
  "mcp.form.environment.retargeted":
    "Die Starteinstellungen ändern sich. Gib diese Werte erneut ein oder entferne sie.",
  "mcp.form.description": "Beschreibung",
  "mcp.form.handshakeMs": "Verbindungs-Timeout (Sekunden)",
  "mcp.form.handshakeMs.missing": "Gib die Anzahl der Sekunden ein.",
  "mcp.form.handshakeMs.decrease": "Timeout verkürzen",
  "mcp.form.handshakeMs.increase": "Timeout verlängern",
  "mcp.test": "Verbindung testen",
  "mcp.test.needsSaved":
    "Vor dem Speichern nicht testbar: Gespeicherte Werte werden nie wieder ausgelesen. Danach verbindet sich der Server von selbst neu.",
  "mcp.connectionOk": "Verbindung OK",
  "mcp.testOutcome.timedOut":
    "Zeitüberschreitung beim Verbindungstest. Prüfe den Server und versuche es erneut.",
  "mcp.testOutcome.failed":
    "Der Server hat keine Verbindung hergestellt oder keine gültige Tool-Liste geliefert. Prüfe die Einstellungen und versuche es erneut.",
  "mcp.delete.title": "„{{server}}“ löschen?",
  "mcp.delete.body":
    "Seine Tools werden ebenfalls entfernt. Du kannst ihn später wieder hinzufügen.",
  "mcp.import": "Aus JSON importieren",
  "mcp.import.config": "JSON-Konfiguration",
  "mcp.import.confirm": "Importieren",
  "mcp.import.ok_one": "{{count}} Server importiert",
  "mcp.import.ok_other": "{{count}} Server importiert",
  "mcp.import.partial_one": "{{count}} von {{total}} Servern importiert.",
  "mcp.import.partial_other": "{{count}} von {{total}} Servern importiert.",
  "mcp.import.invalidJson": "Gib gültiges JSON ein.",
  "mcp.import.invalidShape":
    "Verwende eine gültige MCP-Konfiguration mit einem „mcpServers“-Objekt.",
  "mcp.import.empty": "Füge unter „mcpServers“ mindestens einen Server hinzu.",
  "mcp.import.invalidName":
    "„{{server}}“ ist als Servername nicht möglich. Verwende bis zu 32 Kleinbuchstaben, Ziffern, Punkte, Unter- oder Bindestriche und beginne mit einem Buchstaben oder einer Ziffer.",
  "mcp.import.unsupportedTransport":
    "Nicht unterstützter „type“ für Server „{{server}}“. Verwende „stdio“ oder „http“.",
  "mcp.import.missingTransport":
    "Gib für Server „{{server}}“ entweder einen Befehl oder eine URL an.",
  "mcp.import.missingCommand":
    "Füge für den Server „{{server}}“ einen Befehl hinzu.",
  "mcp.import.launch":
    "Wähle ein Programm für „{{server}}“ und einen Ordner, falls die Konfiguration ein Verzeichnis nennt.",
  "mcp.import.missingUrl": "Füge für den Server „{{server}}“ eine URL hinzu.",
  "mcp.import.headerConflict":
    "Server „{{server}}“ deklariert „{{header}}“ mehrfach. Behalte eine Deklaration.",
  "mcp.import.invalidTimeout":
    "Der „timeout“ des Servers „{{server}}“ muss eine ganze Zahl von Millisekunden größer als 0 sein.",
  "mcpStatus.mcp_authorization_required":
    "Dieser Server verlangt eine Anmeldung, bevor er nutzbar ist.",
  "mcpStatus.mcp_authorization_failed":
    "Die Anmeldung wurde nicht abgeschlossen. Versuche es erneut.",
  "mcpStatus.mcp_dial_failed":
    "Dieser Server ist nicht erreichbar — prüfe Befehl oder URL und versuche es erneut.",
  "mcpStatus.mcp_tool_discovery_failed":
    "Verbunden, aber dieser Server hat keine verwendbare Tool-Liste geliefert. Prüfe den Server und versuche es erneut.",
  "mcpStatus.mcp_configuration_failed":
    "Die Konfiguration oder die gespeicherten Anmeldedaten dieses Servers konnten nicht verwendet werden. Prüfe die Einstellungen und versuche es erneut.",
};
