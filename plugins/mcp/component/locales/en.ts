export const en: Record<string, string> = {
  title: "MCP servers",
  "mcp.search": "Search servers",
  "mcp.search.none": "No matching servers",
  "mcp.empty": "No MCP servers yet",
  "mcp.error.load": "Couldn’t load servers",
  "mcp.group.user": "Added servers",
  "mcp.group.installation": "Plugin servers",
  "mcp.add": "Add server",
  "mcp.add.more": "Other ways to add a server",
  "mcp.edit": "Edit “{{server}}”",
  "mcp.actions": "More actions for {{server}}",
  "mcp.enable.aria": "Enable {{server}}",
  "mcp.reconnect": "Reconnect",
  "mcp.said.added": "Server added.",
  "mcp.said.saved": "Server saved.",
  "mcp.said.deleted": "Server deleted.",
  "mcp.toolCount_one": "{{count}} tool",
  "mcp.toolCount_other": "{{count}} tools",
  "mcp.status.connecting": "Connecting…",
  "mcp.status.disconnected": "Disconnected",
  "mcp.signIn": "Sign in",
  "mcp.signIn.continue": "Complete the sign-in in your browser.",
  "mcp.signIn.open": "Open sign-in page",
  "mcp.refused.changed":
    "This server changed in the meantime. Check the latest version and try again.",
  "mcp.tools.label": "Tools of {{server}}",
  "mcp.tools.name": "Tool",
  "mcp.tools.enabled": "Enabled",
  "mcp.tools.enable.aria": "Enable {{tool}}",
  "mcp.tools.autoApprove": "Auto\u2011approve",
  "mcp.tools.autoApprove.aria": "Auto-approve {{tool}}",
  "mcp.tools.unavailable": "Currently unavailable",
  "mcp.tools.nameConflict":
    "Available as {{name}}. The short name is also used by {{sources}}.",
  "mcp.tools.empty": "This server offers no tools.",
  "mcp.tools.afterConnect": "Its tools appear here once it is connected.",
  "mcp.error.loadTools": "Couldn’t load tools",
  "mcp.error.loadAutoApproveRules": "Couldn’t load auto-approve rules",
  "mcp.form.name": "Name",
  "mcp.form.name.missing": "Enter a name.",
  "mcp.form.name.invalid":
    "Use up to 32 lowercase letters, digits, dots, underscores or hyphens, and start with a letter or digit.",
  "mcp.form.transport": "Connection",
  "mcp.transport.http": "HTTP",
  "mcp.transport.stdio": "Local program",
  "mcp.form.url": "URL",
  "mcp.form.url.missing":
    "Enter an address that starts with http:// or https://.",
  "mcp.form.authorization": "Authorization header",
  "mcp.form.authorization.retargeted":
    "The URL changed. Enter the value again or remove it.",
  "mcp.form.headers": "Other request headers",
  "mcp.form.headers.add": "Add header",
  "mcp.form.headers.missing": "Enter a name for each header.",
  "mcp.form.headers.invalid":
    "Give each header its own name. Authorization has a field of its own.",
  "mcp.form.headers.retargeted":
    "The URL changed. Enter these values again or remove them.",
  "mcp.form.secret.stored": "Saved. Leave empty to keep it.",
  "mcp.form.secret.removed": "Removed when you save",
  "mcp.form.secret.keep": "Keep",
  "mcp.form.secret.remove": "Remove",
  "mcp.form.rows.name": "Name",
  "mcp.form.rows.value": "Value",
  "mcp.form.rows.remove": "Remove row",
  "mcp.form.launch": "Launch settings",
  "mcp.form.launch.hidden":
    "Saved arguments and variables aren’t shown again. To change them, enter them anew.",
  "mcp.form.launch.replaced": "Saving replaces them with what you enter below.",
  "mcp.form.launch.change": "Change",
  "mcp.form.launch.keep": "Keep as saved",
  "mcp.form.executable": "Program",
  "mcp.form.executable.choose": "Choose a program",
  "mcp.form.executable.none":
    "No programs are enabled in the Runtime configuration.",
  "mcp.form.executable.missing": "Choose a program.",
  "mcp.form.workspace": "Folder",
  "mcp.form.workspace.default": "None",
  "mcp.form.args": "Arguments",
  "mcp.form.args.add": "Add argument",
  "mcp.form.args.value": "Argument",
  "mcp.form.environment": "Environment variables",
  "mcp.form.environment.add": "Add variable",
  "mcp.form.environment.missing": "Enter a name for each variable.",
  "mcp.form.environment.invalid": "Use a different name for each variable.",
  "mcp.form.environment.retargeted":
    "The launch settings change. Enter these values again or remove them.",
  "mcp.form.description": "Description",
  "mcp.form.handshakeMs": "Connection timeout (seconds)",
  "mcp.form.handshakeMs.missing": "Enter the number of seconds.",
  "mcp.form.handshakeMs.decrease": "Shorter timeout",
  "mcp.form.handshakeMs.increase": "Longer timeout",
  "mcp.test": "Test connection",
  "mcp.test.needsSaved":
    "This can’t be tested before it is saved, because saved values are never read back. Once saved, the server reconnects by itself.",
  "mcp.connectionOk": "Connection OK",
  "mcp.testOutcome.timedOut":
    "The connection test timed out. Check the server and try again.",
  "mcp.testOutcome.failed":
    "The server didn’t connect or didn’t offer a valid tool list. Check its settings and retry.",
  "mcp.delete.title": "Delete “{{server}}”?",
  "mcp.delete.body":
    "Its tools are removed with it. You can add it again later.",
  "mcp.import": "Import from JSON",
  "mcp.import.config": "JSON configuration",
  "mcp.import.confirm": "Import",
  "mcp.import.ok_one": "Imported {{count}} server",
  "mcp.import.ok_other": "Imported {{count}} servers",
  "mcp.import.partial_one": "Imported {{count}} of {{total}} servers.",
  "mcp.import.partial_other": "Imported {{count}} of {{total}} servers.",
  "mcp.import.invalidJson": "Enter valid JSON.",
  "mcp.import.invalidShape":
    "Use a valid MCP configuration with an “mcpServers” object.",
  "mcp.import.empty": "Add at least one server under “mcpServers”.",
  "mcp.import.invalidName":
    "“{{server}}” can’t be a server name. Use up to 32 lowercase letters, digits, dots, underscores or hyphens, and start with a letter or digit.",
  "mcp.import.unsupportedTransport":
    "Unsupported “type” for server “{{server}}”. Use “stdio” or “http”.",
  "mcp.import.missingTransport":
    "Give server “{{server}}” either a command or a URL.",
  "mcp.import.missingCommand": "Add a command for server “{{server}}”.",
  "mcp.import.launch":
    "Choose a program for “{{server}}”, and a folder if the configuration names a directory.",
  "mcp.import.missingUrl": "Add a URL for server “{{server}}”.",
  "mcp.import.headerConflict":
    "Server “{{server}}” declares “{{header}}” more than once. Keep one declaration.",
  "mcp.import.invalidTimeout":
    "The “timeout” of server “{{server}}” must be a whole number of milliseconds above 0.",
  "mcpStatus.mcp_authorization_required":
    "This server needs you to sign in before it can be used.",
  "mcpStatus.mcp_authorization_failed": "Sign-in didn’t complete. Try again.",
  "mcpStatus.mcp_dial_failed":
    "Couldn’t reach this server — check the command or URL and retry.",
  "mcpStatus.mcp_tool_discovery_failed":
    "Connected, but this server didn’t return a usable tool list. Check the server and retry.",
  "mcpStatus.mcp_configuration_failed":
    "This server’s configuration or saved credentials couldn’t be used. Review its settings and retry.",
};
