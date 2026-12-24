export const es: Record<string, string> = {
  title: "Servidores MCP",
  "mcp.search": "Buscar servidores",
  "mcp.search.none": "Ningún servidor coincide",
  "mcp.empty": "Aún no hay servidores MCP",
  "mcp.error.load": "No se pudieron cargar los servidores",
  "mcp.group.user": "Servidores añadidos",
  "mcp.group.installation": "Servidores de plugins",
  "mcp.add": "Añadir servidor",
  "mcp.add.more": "Otras formas de añadir un servidor",
  "mcp.edit": "Editar «{{server}}»",
  "mcp.actions": "Más acciones para {{server}}",
  "mcp.enable.aria": "Activar {{server}}",
  "mcp.reconnect": "Reconectar",
  "mcp.said.added": "Servidor añadido.",
  "mcp.said.saved": "Servidor guardado.",
  "mcp.said.deleted": "Servidor eliminado.",
  "mcp.toolCount_one": "{{count}} herramienta",
  "mcp.toolCount_many": "{{count}} herramientas",
  "mcp.toolCount_other": "{{count}} herramientas",
  "mcp.status.connecting": "Conectando…",
  "mcp.status.disconnected": "Desconectado",
  "mcp.signIn": "Iniciar sesión",
  "mcp.signIn.continue": "Completa el inicio de sesión en el navegador.",
  "mcp.signIn.open": "Abrir página de acceso",
  "mcp.refused.changed":
    "Este servidor cambió entretanto. Revisa la versión más reciente e inténtalo de nuevo.",
  "mcp.tools.label": "Herramientas de {{server}}",
  "mcp.tools.name": "Herramienta",
  "mcp.tools.enabled": "Activada",
  "mcp.tools.enable.aria": "Activar {{tool}}",
  "mcp.tools.autoApprove": "Aprobar automáticamente",
  "mcp.tools.autoApprove.aria": "Aprobar automáticamente {{tool}}",
  "mcp.tools.unavailable": "No disponible por ahora",
  "mcp.tools.nameConflict":
    "Disponible como {{name}}. {{sources}} también usa el nombre corto.",
  "mcp.tools.empty": "Este servidor no ofrece herramientas.",
  "mcp.tools.afterConnect": "Sus herramientas aparecen aquí cuando se conecta.",
  "mcp.error.loadTools": "No se pudieron cargar las herramientas",
  "mcp.error.loadAutoApproveRules":
    "No se pudieron cargar las reglas de aprobación automática",
  "mcp.form.name": "Nombre",
  "mcp.form.name.missing": "Escribe un nombre.",
  "mcp.form.name.invalid":
    "Usa hasta 32 letras minúsculas, dígitos, puntos, guiones bajos o guiones, y empieza por una letra o un dígito.",
  "mcp.form.transport": "Conexión",
  "mcp.transport.http": "HTTP",
  "mcp.transport.stdio": "Programa local",
  "mcp.form.url": "URL",
  "mcp.form.url.missing":
    "Escribe una dirección que empiece por http:// o https://.",
  "mcp.form.authorization": "Cabecera Authorization",
  "mcp.form.authorization.retargeted":
    "La URL cambió. Vuelve a escribir el valor o quítalo.",
  "mcp.form.headers": "Otras cabeceras de solicitud",
  "mcp.form.headers.add": "Añadir cabecera",
  "mcp.form.headers.missing": "Escribe un nombre para cada cabecera.",
  "mcp.form.headers.invalid":
    "Cada cabecera necesita un nombre distinto. Authorization tiene su propio campo.",
  "mcp.form.headers.retargeted":
    "La URL cambió. Vuelve a escribir estos valores o quítalos.",
  "mcp.form.secret.stored": "Guardado; vacío no cambia",
  "mcp.form.secret.removed": "Se quita al guardar",
  "mcp.form.secret.keep": "Conservar",
  "mcp.form.secret.remove": "Quitar",
  "mcp.form.rows.name": "Nombre",
  "mcp.form.rows.value": "Valor",
  "mcp.form.rows.remove": "Quitar fila",
  "mcp.form.launch": "Configuración de inicio",
  "mcp.form.launch.hidden":
    "Los argumentos y variables guardados no vuelven a mostrarse. Para cambiarlos, escríbelos de nuevo.",
  "mcp.form.launch.replaced":
    "Al guardar se sustituye por lo que escribas abajo.",
  "mcp.form.launch.change": "Cambiar",
  "mcp.form.launch.keep": "Conservar la guardada",
  "mcp.form.executable": "Programa",
  "mcp.form.executable.choose": "Elegir programa",
  "mcp.form.executable.none":
    "No hay programas habilitados en la configuración de Runtime.",
  "mcp.form.executable.missing": "Elige un programa.",
  "mcp.form.workspace": "Carpeta",
  "mcp.form.workspace.default": "Ninguna",
  "mcp.form.args": "Argumentos",
  "mcp.form.args.add": "Añadir argumento",
  "mcp.form.args.value": "Argumento",
  "mcp.form.environment": "Variables de entorno",
  "mcp.form.environment.add": "Añadir variable",
  "mcp.form.environment.missing": "Escribe un nombre para cada variable.",
  "mcp.form.environment.invalid": "Usa un nombre distinto para cada variable.",
  "mcp.form.environment.retargeted":
    "La configuración de inicio cambia. Vuelve a escribir estos valores o quítalos.",
  "mcp.form.description": "Descripción",
  "mcp.form.handshakeMs": "Límite de conexión (segundos)",
  "mcp.form.handshakeMs.missing": "Escribe el número de segundos.",
  "mcp.form.handshakeMs.decrease": "Acortar el límite",
  "mcp.form.handshakeMs.increase": "Ampliar el límite",
  "mcp.test": "Probar conexión",
  "mcp.test.needsSaved":
    "No se puede probar antes de guardar: los valores guardados no vuelven a leerse. Al guardar, el servidor se reconecta solo.",
  "mcp.connectionOk": "Conexión correcta",
  "mcp.testOutcome.timedOut":
    "La prueba de conexión superó el tiempo límite. Revisa el servidor e inténtalo de nuevo.",
  "mcp.testOutcome.failed":
    "El servidor no se conectó o no ofreció una lista de herramientas válida. Revisa su configuración y vuelve a intentarlo.",
  "mcp.delete.title": "¿Eliminar «{{server}}»?",
  "mcp.delete.body":
    "Sus herramientas también se eliminan. Puedes volver a añadirlo más tarde.",
  "mcp.import": "Importar desde JSON",
  "mcp.import.config": "Configuración JSON",
  "mcp.import.confirm": "Importar",
  "mcp.import.ok_one": "{{count}} servidor importado",
  "mcp.import.ok_many": "{{count}} de servidores importados",
  "mcp.import.ok_other": "{{count}} servidores importados",
  "mcp.import.partial_one": "Se importó {{count}} de {{total}} servidores.",
  "mcp.import.partial_many": "Se importaron {{count}} de {{total}} servidores.",
  "mcp.import.partial_other":
    "Se importaron {{count}} de {{total}} servidores.",
  "mcp.import.invalidJson": "Introduce un JSON válido.",
  "mcp.import.invalidShape":
    "Usa una configuración MCP válida con un objeto «mcpServers».",
  "mcp.import.empty": "Añade al menos un servidor en «mcpServers».",
  "mcp.import.invalidName":
    "«{{server}}» no puede ser un nombre de servidor. Usa hasta 32 letras minúsculas, dígitos, puntos, guiones bajos o guiones, y empieza por una letra o un dígito.",
  "mcp.import.unsupportedTransport":
    "El «type» del servidor «{{server}}» no está admitido. Usa «stdio» o «http».",
  "mcp.import.missingTransport":
    "Indica un comando o una URL para el servidor «{{server}}», pero no ambos.",
  "mcp.import.missingCommand":
    "Añade un comando para el servidor «{{server}}».",
  "mcp.import.launch":
    "Elige un programa para «{{server}}», y una carpeta si la configuración indica un directorio.",
  "mcp.import.missingUrl": "Añade una URL para el servidor «{{server}}».",
  "mcp.import.headerConflict":
    "El servidor «{{server}}» declara «{{header}}» más de una vez. Conserva una sola declaración.",
  "mcp.import.invalidTimeout":
    "El «timeout» del servidor «{{server}}» debe ser un número entero de milisegundos mayor que 0.",
  "mcpStatus.mcp_authorization_required":
    "Este servidor requiere que inicies sesión antes de usarlo.",
  "mcpStatus.mcp_authorization_failed":
    "No se completó el inicio de sesión. Inténtalo de nuevo.",
  "mcpStatus.mcp_dial_failed":
    "No se pudo conectar con este servidor — revisa el comando o la URL y reinténtalo.",
  "mcpStatus.mcp_tool_discovery_failed":
    "Conectado, pero este servidor no devolvió una lista de herramientas utilizable. Revisa el servidor y vuelve a intentarlo.",
  "mcpStatus.mcp_configuration_failed":
    "No se pudo usar la configuración ni las credenciales guardadas de este servidor. Revisa sus ajustes y vuelve a intentarlo.",
};
